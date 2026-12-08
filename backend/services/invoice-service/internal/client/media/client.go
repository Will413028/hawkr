package media

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	pkgmedia "github.com/Will413028/hawkr/go-pkg/media"
	pb "github.com/Will413028/hawkr/go-pkg/proto/media"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"go.uber.org/fx"
	"google.golang.org/grpc"
)

const RefType = pkgmedia.RefTypeCertification

const DefaultDeadline = 30 * time.Second

type Client struct {
	stub     pb.MediaServiceClient
	deadline time.Duration
}

func NewClient(lc fx.Lifecycle, addr string) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("invoice: media peer addr is empty (MEDIA_SERVICE_HOST)")
	}
	conn, err := grpcclient.Dial(addr,
		grpc.WithUnaryInterceptor(interceptor.InternalAuthClientInterceptor("invoice-service", true)),
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("invoice: dial media-service %s: %w", addr, err)
	}
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewClientWithStub(pb.NewMediaServiceClient(conn), DefaultDeadline), nil
}

func NewClientWithStub(stub pb.MediaServiceClient, deadline time.Duration) *Client {
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	return &Client{stub: stub, deadline: deadline}
}

func (c *Client) FinalizeEvidence(ctx context.Context, stagedTokens []string, taxProfileID int64) ([]string, []string, error) {
	if len(stagedTokens) == 0 {
		return nil, nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	refID := strconv.FormatInt(taxProfileID, 10)
	keys := make([]string, 0, len(stagedTokens))
	assetIDs := make([]string, 0, len(stagedTokens))
	for _, token := range stagedTokens {
		info, err := pkgmedia.FinalizeAndLink(ctx, c.stub, token, RefType, refID)
		if err != nil {
			return nil, nil, fmt.Errorf("invoice: finalize tax evidence: %w", err)
		}
		if info.ObjectKey == "" {
			return nil, nil, fmt.Errorf("invoice: media returned empty object_key for staged token")
		}
		keys = append(keys, info.ObjectKey)
		assetIDs = append(assetIDs, info.AssetId)
	}
	return keys, assetIDs, nil
}

func (c *Client) FinalizeUnlockEvidence(ctx context.Context, stagedToken string, operationID int64) (string, error) {
	if stagedToken == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	info, err := pkgmedia.FinalizeAndLink(ctx, c.stub, stagedToken,
		InvoiceDocumentRefType, strconv.FormatInt(operationID, 10))
	if err != nil {
		return "", fmt.Errorf("invoice: finalize unlock evidence (operation %d): %w", operationID, err)
	}
	if info.ObjectKey == "" {
		return "", fmt.Errorf("invoice: media returned empty object_key for unlock evidence (operation %d)", operationID)
	}
	return info.ObjectKey, nil
}

func (c *Client) ReadUnlockEvidence(ctx context.Context, objectKey string, operationID int64) ([]byte, string, string, error) {
	return c.ReadSecure(ctx, objectKey, strconv.FormatInt(operationID, 10))
}

func (c *Client) ReleaseEvidence(ctx context.Context, taxProfileID int64, keepAssetIDs []string) error {
	if len(keepAssetIDs) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()
	return pkgmedia.ReleaseReferences(ctx, c.stub, RefType,
		[]string{strconv.FormatInt(taxProfileID, 10)}, keepAssetIDs)
}

const InvoiceDocumentRefType = pkgmedia.RefTypeInvoiceDocument

func (c *Client) UploadSecure(ctx context.Context, data []byte, filename, contentType, refID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()
	resp, err := c.stub.ServerUploadSecureAndFinalize(ctx, &pb.ServerUploadSecureAndFinalizeRequest{
		FileData:    data,
		Filename:    filename,
		ContentType: contentType,
		RefType:     InvoiceDocumentRefType,
		RefId:       refID,
	})
	if err != nil {
		return "", err
	}
	if resp.GetCode() != 0 {
		return "", fmt.Errorf("media: ServerUploadSecureAndFinalize code=%d msg=%s", resp.GetCode(), resp.GetMessage())
	}
	if resp.GetObjectKey() == "" {
		return "", fmt.Errorf("media: ServerUploadSecureAndFinalize 回 code=0 但 object_key 為空")
	}
	return resp.GetObjectKey(), nil
}

var ErrAssetNotFound = errors.New("media: secure asset not found")

var ErrAssetNotSecure = errors.New("media: asset is not secure")

func (c *Client) ReadSecure(ctx context.Context, objectKey, refID string) (data []byte, contentType, filename string, err error) {
	return c.readSecure(ctx, objectKey, InvoiceDocumentRefType, refID)
}

func (c *Client) ReadTaxEvidence(ctx context.Context, objectKey string, taxProfileID int64) ([]byte, string, string, error) {
	return c.readSecure(ctx, objectKey, RefType, strconv.FormatInt(taxProfileID, 10))
}

func (c *Client) readSecure(ctx context.Context, objectKey, refType, refID string) (data []byte, contentType, filename string, err error) {
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()
	resp, err := c.stub.ServerReadSecureAsset(ctx, &pb.ServerReadSecureAssetRequest{
		ObjectKey: objectKey,
		RefType:   refType,
		RefId:     refID,
	})
	if err != nil {
		return nil, "", "", err
	}
	switch code := resp.GetCode(); code {
	case 0:
	case 403, 404:
		return nil, "", "", fmt.Errorf("%w: object_key=%s: media code=%d msg=%s", ErrAssetNotFound, objectKey, code, resp.GetMessage())
	case 400:
		return nil, "", "", fmt.Errorf("%w: object_key=%s: media msg=%s", ErrAssetNotSecure, objectKey, resp.GetMessage())
	default:
		return nil, "", "", fmt.Errorf("media: ServerReadSecureAsset code=%d msg=%s", code, resp.GetMessage())
	}
	if len(resp.GetFileData()) == 0 {
		return nil, "", "", fmt.Errorf("media: ServerReadSecureAsset 回 code=0 但 file_data 為空")
	}
	return resp.GetFileData(), resp.GetContentType(), resp.GetFilename(), nil
}

type AssetMetadata struct {
	ObjectKey  string
	AssetID    string
	FileName   string
	SizeBytes  string
	UploadedAt string
	MimeType   string
}

func (c *Client) BatchGetEvidenceMetadata(ctx context.Context, objectKeys []string, taxProfileID int64) (map[string]AssetMetadata, error) {
	if len(objectKeys) == 0 {
		return map[string]AssetMetadata{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.BatchGetAssetMetadata(ctx, &pb.BatchGetAssetMetadataRequest{
		RefType:    RefType,
		RefId:      strconv.FormatInt(taxProfileID, 10),
		ObjectKeys: objectKeys,
	})
	if err != nil {
		return nil, fmt.Errorf("invoice: batch get evidence metadata (%d keys): %w", len(objectKeys), err)
	}
	if code := resp.GetCode(); code != 0 {
		return nil, fmt.Errorf("invoice: batch get evidence metadata: downstream code=%d message=%q", code, resp.GetMessage())
	}

	out := make(map[string]AssetMetadata, len(resp.GetData()))
	for _, m := range resp.GetData() {
		if m.GetObjectKey() == "" {
			continue
		}
		out[m.GetObjectKey()] = AssetMetadata{
			ObjectKey:  m.GetObjectKey(),
			AssetID:    m.GetAssetId(),
			FileName:   m.GetFileName(),
			SizeBytes:  m.GetSizeBytes(),
			UploadedAt: m.GetUploadedAt(),
			MimeType:   m.GetMimeType(),
		}
	}
	return out, nil
}
