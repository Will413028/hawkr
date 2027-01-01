//go:build integration

package refusal_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
)

const procurementApp = "procurement.v1.BuyerProcurementAppService"

func requestID(in *stageIDs) *string      { return &in.request }
func revisionID(in *stageIDs) *string     { return &in.revision }
func conversationID(in *stageIDs) *string { return &in.conversation }
func setID(in *stageIDs) *string          { return &in.set }
func candidateID(in *stageIDs) *string    { return &in.candidate }
func runID(in *stageIDs) *string          { return &in.run }
func approvalID(in *stageIDs) *string     { return &in.approval }
func publicationID(in *stageIDs) *string  { return &in.publication }
func responseID(in *stageIDs) *string     { return &in.response }
func interruptID(in *stageIDs) *string    { return &in.interrupt }
func optionID(in *stageIDs) *string       { return &in.option }
func imageID(in *stageIDs) *string        { return &in.image }
func stagedToken(in *stageIDs) *string    { return &in.staged }

func executeRequest(in stageIDs) *pb.ExecuteRfqPublicationRequest {
	return &pb.ExecuteRfqPublicationRequest{
		RequestId: in.request, ClientRequestId: newUUID(), ApprovalId: in.approval, ApprovalVersion: in.approvalVersion,
		ExpectedRevisionId: in.revision, PayloadHash: in.hash,
	}
}

func answerWithImage(in stageIDs, imageRef, staged string) *pb.SubmitAnswerRequest {
	image := &pb.ReferenceImageInput{}
	if staged != "" {
		image.Source = &pb.ReferenceImageInput_StagedToken{StagedToken: staged}
	} else {
		image.Source = &pb.ReferenceImageInput_ReferenceImageId{ReferenceImageId: imageRef}
	}
	return &pb.SubmitAnswerRequest{
		RequestId: in.request, SlotKey: pb.SlotKey_SLOT_KEY_SPEC, ExpectedRevisionId: in.revision, ClientRequestId: newUUID(),
		ReferenceImages: &pb.ReferenceImageList{Images: []*pb.ReferenceImageInput{image}},
	}
}

func priceRange() *pb.BuyerRequestedRange {
	return &pb.BuyerRequestedRange{LowerBoundAmountMinor: 100, UpperBoundAmountMinor: 900}
}

func procurementCases() map[string]caseSetup {
	cases := map[string]caseSetup{}
	add := func(method, field string, build func(w *world) procurementField) {
		cases[key(procurementApp, method, field)] = func(t *testing.T, w *world) probe {
			return w.probeProcurement(t, build(w))
		}
	}
	ctx := context.Background()

	accept := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.AcceptSellerQuote(ctx, as(who, &pb.AcceptSellerQuoteRequest{
				RequestId: in.request, ClientRequestId: newUUID(), SellerResponseId: in.response, ExpectedSellerResponseVersion: in.responseVersion,
				ExpectedSellerFacingHash: in.hash, ReceiverName: "收件人", ReceiverPhone: "0912345678",
				Destination: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020", AddressLines: []string{"測試路一段99號"}},
			})))
		}
	}
	add("AcceptSellerQuote", "request_id", func(w *world) procurementField {
		return procurementField{setup: func(t *testing.T, a actor) *stage { return w.quoted(t, a) }, of: requestID, call: accept(w)}
	})
	add("AcceptSellerQuote", "seller_response_id", func(w *world) procurementField {
		return procurementField{setup: func(t *testing.T, a actor) *stage { return w.quoted(t, a) }, own: true, of: responseID, call: accept(w)}
	})

	add("CancelRun", "run_id", func(w *world) procurementField {
		return procurementField{setup: func(t *testing.T, a actor) *stage { return w.asking(t, a) }, of: runID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.CancelRun(ctx, as(who, &pb.CancelRunRequest{RunId: in.run})))
		}}
	})

	staged := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.stage(t, a) }
	}
	add("DeleteConversation", "conversation_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: conversationID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.DeleteConversation(ctx, as(who, &pb.DeleteConversationRequest{ConversationId: in.conversation, ClientRequestId: newUUID()})))
		}}
	})
	add("RenameConversation", "conversation_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: conversationID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.RenameConversation(ctx, as(who, &pb.RenameConversationRequest{ConversationId: in.conversation, Title: "新標題", ClientRequestId: newUUID()})))
		}}
	})
	add("GetConversationMessages", "conversation_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: conversationID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.GetConversationMessages(ctx, as(who, &pb.GetConversationMessagesRequest{ConversationId: in.conversation})))
		}}
	})
	add("GetRuntimeSnapshot", "conversation_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: conversationID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.GetRuntimeSnapshot(ctx, as(who, &pb.GetRuntimeSnapshotRequest{ConversationId: in.conversation})))
		}}
	})
	add("GetSnapshot", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.GetSnapshot(ctx, as(who, &pb.GetSnapshotRequest{RequestId: in.request})))
		}}
	})
	add("SubmitTurn", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.SubmitTurn(ctx, as(who, &pb.SubmitTurnRequest{RequestId: in.request, Message: "再加一個", ClientRequestId: newUUID()})))
		}}
	})
	add("StartCandidateSearch", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.StartCandidateSearch(ctx, as(who, &pb.StartCandidateSearchRequest{RequestId: in.request, ClientRequestId: newUUID()})))
		}}
	})

	search := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.GetCandidateSearch(ctx, as(who, &pb.GetCandidateSearchRequest{RequestId: in.request, RunId: in.run})))
		}
	}
	add("GetCandidateSearch", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: search(w)}
	})
	add("GetCandidateSearch", "run_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: runID, call: search(w)}
	})

	toggle := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.ToggleSelection(ctx, as(who, &pb.ToggleSelectionRequest{RequestId: in.request, CandidateSetId: in.set, CandidateId: in.candidate, Selected: true})))
		}
	}
	add("ToggleSelection", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: toggle(w)}
	})
	add("ToggleSelection", "candidate_set_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: setID, call: toggle(w)}
	})
	add("ToggleSelection", "candidate_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: candidateID, call: toggle(w)}
	})

	add("WatchRun", "run_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: runID, call: func(who actor, in stageIDs) (proto.Message, error) {
			stream, err := w.procurement.WatchRun(ctx, as(who, &pb.WatchRunRequest{RunId: in.run}))
			if err != nil {
				return nil, err
			}
			defer func() { _ = stream.Close() }()
			last := &pb.WatchRunResponse{}
			for stream.Receive() {
				last = stream.Msg()
			}
			return last, stream.Err()
		}}
	})

	asking := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.asking(t, a) }
	}
	resume := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.ResumeRun(ctx, as(who, &pb.ResumeRunRequest{
				InterruptId: in.interrupt, ClientRequestId: newUUID(),
				Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: in.option}},
			})))
		}
	}
	add("ResumeRun", "interrupt_id", func(w *world) procurementField {
		return procurementField{setup: asking(w), of: interruptID, call: resume(w)}
	})
	add("ResumeRun", "clarification.option_id", func(w *world) procurementField {
		return procurementField{setup: asking(w), own: true, of: optionID, call: resume(w), fresh: func(string) string { return "category-" + newUUID() }}
	})

	revised := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.revised(t, a) }
	}
	rewind := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.Rewind(ctx, as(who, &pb.RewindRequest{
				RequestId: in.request, SlotKey: pb.SlotKey_SLOT_KEY_QUANTITY, ExpectedRevisionId: in.revision, ClientRequestId: newUUID(),
			})))
		}
	}
	add("Rewind", "request_id", func(w *world) procurementField {
		return procurementField{setup: revised(w), of: requestID, call: rewind(w)}
	})
	add("Rewind", "expected_revision_id", func(w *world) procurementField {
		return procurementField{setup: revised(w), own: true, of: revisionID, call: rewind(w)}
	})

	price := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.PreviewRfqPrice(ctx, as(who, &pb.PreviewRfqPriceRequest{
				RequestId: in.request, ExpectedRevisionId: in.revision, BuyerRequestedRange: priceRange(),
			})))
		}
	}
	add("PreviewRfqPrice", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: price(w)}
	})
	add("PreviewRfqPrice", "expected_revision_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: revisionID, call: price(w)}
	})

	preview := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.PreviewRfqPublication(ctx, as(who, &pb.PreviewRfqPublicationRequest{
				RequestId: in.request, ClientRequestId: newUUID(), ExpectedRevisionId: in.revision, BuyerRequestedRange: priceRange(),
				CandidateSetId: in.set, SelectedCandidateIds: []string{in.candidate},
			})))
		}
	}
	add("PreviewRfqPublication", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: preview(w)}
	})
	add("PreviewRfqPublication", "expected_revision_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: revisionID, call: preview(w)}
	})
	add("PreviewRfqPublication", "candidate_set_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: setID, call: preview(w)}
	})
	add("PreviewRfqPublication", "selected_candidate_ids", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: candidateID, call: preview(w)}
	})

	approved := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.approved(t, a) }
	}
	execute := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.ExecuteRfqPublication(ctx, as(who, executeRequest(in))))
		}
	}
	add("ExecuteRfqPublication", "request_id", func(w *world) procurementField {
		return procurementField{setup: approved(w), of: requestID, call: execute(w)}
	})
	add("ExecuteRfqPublication", "approval_id", func(w *world) procurementField {
		return procurementField{setup: approved(w), own: true, of: approvalID, call: execute(w)}
	})
	add("ExecuteRfqPublication", "expected_revision_id", func(w *world) procurementField {
		return procurementField{setup: approved(w), own: true, of: revisionID, call: execute(w)}
	})

	published := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.published(t, a) }
	}
	responses := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.ListSellerResponses(ctx, as(who, &pb.ListSellerResponsesRequest{RequestId: in.request, PublicationId: in.publication})))
		}
	}
	add("ListSellerResponses", "request_id", func(w *world) procurementField {
		return procurementField{setup: published(w), of: requestID, call: responses(w)}
	})
	add("ListSellerResponses", "publication_id", func(w *world) procurementField {
		return procurementField{setup: published(w), own: true, of: publicationID, call: responses(w)}
	})

	quoted := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage { return w.quoted(t, a) }
	}
	checkout := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.PreviewQuoteCheckout(ctx, as(who, &pb.PreviewQuoteCheckoutRequest{
				RequestId: in.request, SellerResponseId: in.response, ExpectedSellerResponseVersion: in.responseVersion,
			})))
		}
	}
	add("PreviewQuoteCheckout", "request_id", func(w *world) procurementField {
		return procurementField{setup: quoted(w), of: requestID, call: checkout(w)}
	})
	add("PreviewQuoteCheckout", "seller_response_id", func(w *world) procurementField {
		return procurementField{setup: quoted(w), own: true, of: responseID, call: checkout(w)}
	})

	put := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.PutShortlistEntry(ctx, as(who, &pb.PutShortlistEntryRequest{
				RequestId: in.request, SellerResponseId: in.response, SellerResponseVersion: in.responseVersion,
			})))
		}
	}
	add("PutShortlistEntry", "request_id", func(w *world) procurementField {
		return procurementField{setup: quoted(w), of: requestID, call: put(w)}
	})
	add("PutShortlistEntry", "seller_response_id", func(w *world) procurementField {
		return procurementField{setup: quoted(w), own: true, of: responseID, call: put(w)}
	})

	shortlisted := func(w *world) func(*testing.T, actor) *stage {
		return func(t *testing.T, a actor) *stage {
			s := w.quoted(t, a)
			if _, err := put(w)(a, s.stageIDs); err != nil {
				t.Fatal(err)
			}
			return s
		}
	}
	remove := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.DeleteShortlistEntry(ctx, as(who, &pb.DeleteShortlistEntryRequest{
				RequestId: in.request, SellerResponseId: in.response, SellerResponseVersion: in.responseVersion,
			})))
		}
	}
	add("DeleteShortlistEntry", "request_id", func(w *world) procurementField {
		return procurementField{setup: shortlisted(w), of: requestID, call: remove(w)}
	})
	add("DeleteShortlistEntry", "seller_response_id", func(w *world) procurementField {
		return procurementField{setup: shortlisted(w), own: true, of: responseID, call: remove(w)}
	})

	answer := func(w *world) func(actor, stageIDs) (proto.Message, error) {
		return func(who actor, in stageIDs) (proto.Message, error) {
			return reply(w.procurement.SubmitAnswer(ctx, as(who, &pb.SubmitAnswerRequest{
				RequestId: in.request, SlotKey: pb.SlotKey_SLOT_KEY_SPEC, FreeText: "藍色", ExpectedRevisionId: in.revision, ClientRequestId: newUUID(),
			})))
		}
	}
	add("SubmitAnswer", "request_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), of: requestID, call: answer(w)}
	})
	add("SubmitAnswer", "expected_revision_id", func(w *world) procurementField {
		return procurementField{setup: staged(w), own: true, of: revisionID, call: answer(w)}
	})
	add("SubmitAnswer", "reference_images.images.reference_image_id", func(w *world) procurementField {
		return procurementField{
			setup: func(t *testing.T, a actor) *stage { return w.illustrated(t, a) }, own: true, of: imageID,
			call: func(who actor, in stageIDs) (proto.Message, error) {
				return reply(w.procurement.SubmitAnswer(ctx, as(who, answerWithImage(in, in.image, ""))))
			},
		}
	})
	add("SubmitAnswer", "reference_images.images.staged_token", func(w *world) procurementField {
		return procurementField{
			setup: func(t *testing.T, a actor) *stage {
				s := w.stage(t, a)
				s.staged = w.stagedImage(t, a)
				return s
			},
			own: true, of: stagedToken, fresh: unknownToken,
			call: func(who actor, in stageIDs) (proto.Message, error) {
				return reply(w.procurement.SubmitAnswer(ctx, as(who, answerWithImage(in, "", in.staged))))
			},
		}
	})
	return cases
}
