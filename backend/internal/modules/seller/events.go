package seller

import "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"

const (
	StoreOpenedShippingSubscriber = model.StoreOpenedShippingSubscriber
	StoreOpenedMeasureSubscriber  = model.StoreOpenedMeasureSubscriber
	StoreClosedMeasureSubscriber  = model.StoreClosedMeasureSubscriber
	StoreRetiredMeasureSubscriber = model.StoreRetiredMeasureSubscriber
)

type StoreOpened = model.StoreOpened

type StoreProfileWritten = model.StoreProfileWritten

type StoreProfileUpdated = model.StoreProfileUpdated

type StoreProfileUpdateRepeated = model.StoreProfileUpdateRepeated

type StoreSuspended = model.StoreSuspended

type StoreUnsuspended = model.StoreUnsuspended

type StoreClosing = model.StoreClosing

type StoreClosingReasonAdded = model.StoreClosingReasonAdded

type StoreResumed = model.StoreResumed

type StoreClosed = model.StoreClosed

type StoreReopened = model.StoreReopened

type StoreRetired = model.StoreRetired

type KYCSubmitted = model.KYCSubmitted

type KYCApproved = model.KYCApproved

type KYCRejected = model.KYCRejected

type KYCCancelled = model.KYCCancelled
