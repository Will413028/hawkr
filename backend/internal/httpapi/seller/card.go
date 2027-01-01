package seller

import (
	"strconv"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func ToStoreCard(images rpc.Images, c model.StoreCard) (*commonpb.StoreCard, error) {
	out := &commonpb.StoreCard{
		Id: c.StoreID.String(), StoreCode: strconv.FormatInt(c.StoreCode, 10), Name: c.Name,
		Status: rpc.EnumToProto[commonpb.StoreCardStatus](c.Status), RegionCode: deref(c.RegionCode),
		AdministrativeArea: deref(c.AdministrativeArea), Locality: deref(c.Locality),
	}
	for _, image := range []struct {
		key *string
		dst **commonpb.Image
	}{{c.LogoKey, &out.Logo}, {c.CoverKey, &out.CoverImage}} {
		if image.key == nil {
			continue
		}
		if err := rpc.ObjectKey(*image.key); err != nil {
			return nil, err
		}
		*image.dst = images.Image(*image.key)
	}
	return out, nil
}
