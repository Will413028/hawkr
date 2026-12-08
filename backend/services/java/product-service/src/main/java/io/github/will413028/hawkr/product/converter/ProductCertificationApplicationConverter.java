package io.github.will413028.hawkr.product.converter;

import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity;
import io.github.will413028.hawkr.product.domain.ProductPublicationPolicy;
import io.github.will413028.hawkr.product.entity.projection.ProductPublicationBriefProjection;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity.GovVerifyPayload;
import io.github.will413028.hawkr.product.entity.ProductCertificationReviewEventEntity;
import io.github.will413028.hawkr.product.grpc.GovVerifyResult;
import io.github.will413028.hawkr.product.grpc.ProductCertificationApplication;
import io.github.will413028.hawkr.product.grpc.ProductCertificationReviewEvent;
import io.github.will413028.hawkr.product.grpc.ProductCertificationSummary;
import org.springframework.stereotype.Component;

@Component
public class ProductCertificationApplicationConverter {
    public ProductCertificationApplication toSellerProto(ProductCertificationApplicationEntity entity) {
        return baseBuilder(entity).build();
    }

    public ProductCertificationApplication toAdminProto(ProductCertificationApplicationEntity entity,
                                                        ProductPublicationBriefProjection productBrief,
                                                        ProductCertificationApplicationEntity currentApproved) {
        ProductCertificationApplication.Builder builder = baseBuilder(entity);

        builder.setSubmittedByAccountId(ProtoConversionUtils.formatLong(entity.getSubmittedByAccountId()));
        builder.setInternalNote(nullToEmpty(entity.getInternalNote()));
        builder.setProductName(productBrief == null ? "" : nullToEmpty(productBrief.name()));
        if (productBrief != null) {
            builder.setProductPublicationState(ProductPublicationPolicy.deriveState(
                    productBrief.firstPublishedAt(),
                    productBrief.status(),
                    productBrief.deletedAt(),
                    productBrief.sellerDeletedAt(),
                    productBrief.storeExposable()).value());
        }

        if (entity.getGovVerifyPayload() != null) {
            builder.setGovVerifyPayload(toGovVerifyResultProto(entity.getGovVerifyPayload()));
        }
        if (currentApproved != null) {
            builder.setCurrentApproved(toSummaryProto(currentApproved));
        }
        return builder.build();
    }

    public ProductCertificationSummary toSummaryProto(ProductCertificationApplicationEntity entity) {
        return ProductCertificationSummary.newBuilder()
                .setId(ProtoConversionUtils.formatLong(entity.getId()))
                .setCertificationType(ProtoConversionUtils.formatInt(entity.getCertificationType()))
                .setCertificateNo(nullToEmpty(entity.getCertificateNo()))
                .setStatus(nullToEmpty(entity.getStatus()))
                .setGovVerifyState(nullToEmpty(entity.getGovVerifyState()))
                .setReviewedAt(ProtoConversionUtils.formatIso8601(entity.getReviewedAt()))
                .build();
    }

    public GovVerifyResult toGovVerifyResultProto(GovVerifyPayload payload) {
        return GovVerifyResult.newBuilder()
                .setCertType(nullToEmpty(payload.getCertType()))
                .setCertNo(nullToEmpty(payload.getCertNo()))
                .setQueriedAt(nullToEmpty(payload.getQueriedAt()))
                .setFound(Boolean.TRUE.equals(payload.getFound()))
                .setValidity(nullToEmpty(payload.getValidity()))
                .setStatusRaw(nullToEmpty(payload.getStatusRaw()))
                .setExpiresOn(nullToEmpty(payload.getExpiresOn()))
                .setHolderName(nullToEmpty(payload.getHolderName()))
                .setHolderAddress(nullToEmpty(payload.getHolderAddress()))
                .setIssuerName(nullToEmpty(payload.getIssuerName()))
                .setProductSummary(nullToEmpty(payload.getProductSummary()))
                .setMatchedCount(ProtoConversionUtils.formatInt(payload.getMatchedCount()))
                .setRawExcerptJson(nullToEmpty(payload.getRawExcerptJson()))
                .build();
    }

    public ProductCertificationReviewEvent toAdminProto(ProductCertificationReviewEventEntity entity) {
        return ProductCertificationReviewEvent.newBuilder()
                .setId(ProtoConversionUtils.formatLong(entity.getId()))
                .setApplicationId(ProtoConversionUtils.formatLong(entity.getApplicationId()))
                .setAction(nullToEmpty(entity.getAction()))
                .setFromStatus(nullToEmpty(entity.getFromStatus()))
                .setToStatus(nullToEmpty(entity.getToStatus()))
                .setActorRole(nullToEmpty(entity.getActorRole()))
                .setActorAccountId(ProtoConversionUtils.formatLong(entity.getActorAccountId()))
                .setCertificationType(ProtoConversionUtils.formatInt(entity.getCertificationType()))
                .setCertificateNo(nullToEmpty(entity.getCertificateNo()))
                .setReasonCode(nullToEmpty(entity.getReasonCode()))
                .setPublicReason(nullToEmpty(entity.getPublicReason()))
                .setInternalNote(nullToEmpty(entity.getInternalNote()))
                .setApplicationVersion(ProtoConversionUtils.formatLong(entity.getApplicationVersion()))
                .setTraceId(nullToEmpty(entity.getTraceId()))
                .setCreatedAt(ProtoConversionUtils.formatIso8601(entity.getCreatedAt()))
                .build();
    }

    private ProductCertificationApplication.Builder baseBuilder(ProductCertificationApplicationEntity entity) {
        return ProductCertificationApplication.newBuilder()
                .setId(ProtoConversionUtils.formatLong(entity.getId()))
                .setProductId(ProtoConversionUtils.formatLong(entity.getProductId()))
                .setStoreId(ProtoConversionUtils.formatLong(entity.getStoreId()))
                .setCertificationType(ProtoConversionUtils.formatInt(entity.getCertificationType()))
                .setCertificateNo(nullToEmpty(entity.getCertificateNo()))
                .setStatus(nullToEmpty(entity.getStatus()))
                .setSource(nullToEmpty(entity.getSource()))
                .setRequiresManualReview(Boolean.TRUE.equals(entity.getRequiresManualReview()))
                .setGovVerifyState(nullToEmpty(entity.getGovVerifyState()))
                .setGovVerifiedAt(ProtoConversionUtils.formatIso8601(entity.getGovVerifiedAt()))
                .setSubmittedAt(ProtoConversionUtils.formatIso8601(entity.getSubmittedAt()))
                .setReviewedAt(ProtoConversionUtils.formatIso8601(entity.getReviewedAt()))
                .setReviewedByAccountId(ProtoConversionUtils.formatLong(entity.getReviewedByAccountId()))
                .setReasonCode(nullToEmpty(entity.getReasonCode()))
                .setPublicReason(nullToEmpty(entity.getPublicReason()))
                .setVersion(ProtoConversionUtils.formatLong(entity.getVersion()));
    }

    private String nullToEmpty(String value) {
        return value == null ? "" : value;
    }
}
