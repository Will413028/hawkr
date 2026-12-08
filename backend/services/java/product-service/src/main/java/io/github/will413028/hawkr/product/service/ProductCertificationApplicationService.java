package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.context.ObsKeys;
import io.github.will413028.hawkr.common.obs.util.IdGenerator;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.common.utils.code.CodeMetaValidator;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationGovVerifyState;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationRejectReason;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationReviewAction;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationSource;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationStatus;
import io.github.will413028.hawkr.common.utils.code.ProductEventType;
import io.github.will413028.hawkr.product.domain.CertificationTypeRules;
import io.github.will413028.hawkr.product.domain.ProductCertificationRules;
import io.github.will413028.hawkr.product.dto.response.CertificationApplicationRefDTO;
import io.github.will413028.hawkr.product.dto.response.CertificationWarningDTO;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity.GovVerifyPayload;
import io.github.will413028.hawkr.product.entity.ProductCertificationReviewEventEntity;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.mq.ProductEventPublisher;
import io.github.will413028.hawkr.product.mq.dto.ProductCertificationDecidedPayload;
import io.github.will413028.hawkr.product.mq.dto.ProductCertificationVerifyRequestedPayload;
import io.github.will413028.hawkr.product.repository.ProductCertificationApplicationRepository;
import io.github.will413028.hawkr.product.repository.ProductCertificationReviewEventRepository;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.slf4j.MDC;
import org.springframework.dao.DataAccessException;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;

import java.time.LocalDateTime;
import java.time.temporal.ChronoUnit;
import java.util.concurrent.TimeUnit;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.function.Supplier;

@Service
public class ProductCertificationApplicationService {
    private static final ObsLogger log = ObsLogger.forClass(ProductCertificationApplicationService.class);

    private final ProductCertificationApplicationRepository applicationRepository;
    private final ProductCertificationReviewEventRepository reviewEventRepository;
    private final ProductRepository productRepository;
    private final GovCertificationService govCertificationService;
    private final ProductCacheService cacheService;
    private final ProductRevalidationService revalidationService;
    private final IdempotencyService idempotencyService;
    private final ObjectMapper objectMapper;
    private final ProductEventPublisher eventPublisher;
    private final SellerGrpcClient sellerGrpcClient;
    private final StringRedisTemplate redisTemplate;

    public ProductCertificationApplicationService(
            ProductCertificationApplicationRepository applicationRepository,
            ProductCertificationReviewEventRepository reviewEventRepository,
            ProductRepository productRepository,
            GovCertificationService govCertificationService,
            ProductCacheService cacheService,
            ProductRevalidationService revalidationService,
            IdempotencyService idempotencyService,
            ObjectMapper objectMapper,
            ProductEventPublisher eventPublisher,
            SellerGrpcClient sellerGrpcClient,
            StringRedisTemplate redisTemplate) {
        this.applicationRepository = applicationRepository;
        this.reviewEventRepository = reviewEventRepository;
        this.productRepository = productRepository;
        this.govCertificationService = govCertificationService;
        this.cacheService = cacheService;
        this.revalidationService = revalidationService;
        this.idempotencyService = idempotencyService;
        this.objectMapper = objectMapper;
        this.eventPublisher = eventPublisher;
        this.sellerGrpcClient = sellerGrpcClient;
        this.redisTemplate = redisTemplate;
    }

    public record CertificationInput(String certificationType, String certificateNo) {
    }

    public record CertificationSyncCommand(Long productId,
                                           Long storeId,
                                           Long submittedByAccountId,
                                           String source,
                                           boolean updateCertifications,
                                           List<CertificationInput> certifications) {
    }

    public record Paged<T>(List<T> records, long total) {
    }

    @Transactional(propagation = Propagation.REQUIRED)
    public List<CertificationWarningDTO> syncFromProductWrite(CertificationSyncCommand cmd) {
        List<CertificationInput> raw = cmd.certifications() == null ? List.of() : cmd.certifications();

        boolean effectiveUpdate = cmd.updateCertifications() || !raw.isEmpty();
        if (!effectiveUpdate) {
            return List.of();
        }

        List<CertificationWarningDTO> warnings = new ArrayList<>();

        List<NormalizedCertification> accepted = new ArrayList<>();
        Set<String> seen = new LinkedHashSet<>();
        for (CertificationInput input : raw) {
            String rawType = input == null ? null : input.certificationType();
            String rawCertNo = input == null ? null : input.certificateNo();
            String type = trimToNull(rawType);

            if (type == null || !CodeMetaValidator.isValidValue(CertificationType.class, type)) {
                log.warn("syncFromProductWrite.invalidType",
                        "認證類型不合法，已剔除該筆",
                        "product_id", String.valueOf(cmd.productId()));
                warnings.add(CertificationWarningDTO.invalidType(rawType, rawCertNo));
                continue;
            }

            CertificationType certType = CertificationType.fromValue(type);
            String certNo = ProductCertificationRules.normalizeCertNo(certType, rawCertNo);
            if (certNo == null) {
                log.warn("syncFromProductWrite.invalidCertNo",
                        "認證編號不合法，已剔除該筆",
                        "product_id", String.valueOf(cmd.productId()));
                warnings.add(CertificationWarningDTO.invalidCertNo(type, rawCertNo));
                continue;
            }
            if (seen.add(type + "|" + certNo)) {
                accepted.add(new NormalizedCertification(certType, certNo));
            }
        }

        for (NormalizedCertification cert : accepted) {
            CertificationWarningDTO warning = syncOne(cmd, cert);
            if (warning != null) {
                warnings.add(warning);
            }
        }

        boolean approvedSetChanged = false;
        List<Integer> submittedTypes = accepted.stream()
                .map(c -> Integer.valueOf(c.type().value()))
                .distinct()
                .toList();
        String actorRole = ProductCertificationRules.actorRoleForSource(cmd.source());
        Long actorAccountId = ProductCertificationRules.ACTOR_SYSTEM.equals(actorRole)
                ? null : cmd.submittedByAccountId();
        LocalDateTime now = DateTimeUtils.nowUtc();
        for (ProductCertificationApplicationEntity stale
                : applicationRepository.lockApprovedByProductExcludingTypes(cmd.productId(), submittedTypes)) {
            int rows = applicationRepository.transitionToTerminalStatus(
                    List.of(stale.getId()),
                    ProductCertificationStatus.APPROVED.value(),
                    ProductCertificationStatus.WITHDRAWN.value(),
                    now);
            if (rows > 0) {
                writeEvent(stale, ProductCertificationReviewAction.WITHDRAW.value(),
                        ProductCertificationStatus.APPROVED.value(),
                        ProductCertificationStatus.WITHDRAWN.value(),
                        actorRole, actorAccountId, null, null, null,
                        stale.getVersion() + 1);
                approvedSetChanged = true;
            }
        }

        if (approvedSetChanged) {
            rebuildProjection(cmd.productId());
        }
        return warnings;
    }

    private CertificationWarningDTO syncOne(CertificationSyncCommand cmd, NormalizedCertification cert) {
        Long productId = cmd.productId();
        Integer typeValue = Integer.valueOf(cert.type().value());
        String certNo = cert.certNo();

        if (!applicationRepository.findByProductTypeCertNoAndStatuses(productId, typeValue, certNo,
                List.of(ProductCertificationStatus.APPROVED.value())).isEmpty()) {
            return null;
        }

        if (!applicationRepository.findByProductTypeCertNoAndStatuses(productId, typeValue, certNo,
                List.of(ProductCertificationStatus.SUBMITTED.value())).isEmpty()) {
            return null;
        }

        boolean requiresManualReview = !applicationRepository.findByProductTypeCertNoAndStatuses(
                productId, typeValue, certNo,
                List.of(ProductCertificationStatus.REJECTED.value(),
                        ProductCertificationStatus.REVOKED.value())).isEmpty();

        supersedeOtherPendingOfSameType(productId, typeValue, certNo);

        GovSnapshot snapshot = resolveGovSnapshotFromCache(cert);

        Long applicationId = TsidUtil.generate();
        LocalDateTime now = DateTimeUtils.nowUtc();
        int inserted = applicationRepository.insertSubmittedIfAbsent(
                applicationId, productId, cmd.storeId(), cmd.submittedByAccountId(),
                typeValue, certNo, cmd.source(), requiresManualReview,
                snapshot.state(), snapshot.payload(), snapshot.verifiedAt(), now);

        if (inserted == 0) {
            log.warn("syncFromProductWrite.concurrentConflict",
                    "ON CONFLICT DO NOTHING 未插入任何列，已跳過該筆認證",
                    "product_id", String.valueOf(productId));
            return CertificationWarningDTO.concurrentConflict(cert.type().value(), certNo);
        }

        ProductCertificationApplicationEntity created =
                applicationRepository.findById(applicationId).orElseThrow(
                        () -> new IllegalStateException("剛插入的認證申請讀不回來，id=" + applicationId));
        writeEvent(created, ProductCertificationReviewAction.SUBMIT.value(),
                null, ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationRules.actorRoleForSource(cmd.source()),
                cmd.submittedByAccountId(), null, null, null, created.getVersion());

        approveBySystemInternal(applicationId, false);

        publishVerifyRequestedIfPending(created, snapshot.state());
        return null;
    }

    private void supersedeOtherPendingOfSameType(Long productId, Integer typeValue, String certNo) {
        List<ProductCertificationApplicationEntity> others =
                applicationRepository.lockSubmittedByProductAndTypeExceptCertNo(productId, typeValue, certNo);
        if (others.isEmpty()) {
            return;
        }
        LocalDateTime now = DateTimeUtils.nowUtc();
        for (ProductCertificationApplicationEntity other : others) {
            int rows = applicationRepository.transitionToTerminalStatus(
                    List.of(other.getId()),
                    ProductCertificationStatus.SUBMITTED.value(),
                    ProductCertificationStatus.SUPERSEDED.value(),
                    now);
            if (rows > 0) {
                writeEvent(other, ProductCertificationReviewAction.SUPERSEDE.value(),
                        ProductCertificationStatus.SUBMITTED.value(),
                        ProductCertificationStatus.SUPERSEDED.value(),
                        ProductCertificationRules.ACTOR_SYSTEM, null, null, null, null,
                        other.getVersion() + 1);
            }
        }
    }

    public boolean rebuildProjection(Long productId) {
        List<ProductCertificationApplicationEntity> approved =
                applicationRepository.findApprovedByProductId(productId);

        List<ProductEntity.CertificationItem> projection = new ArrayList<>(approved.size());
        for (ProductCertificationApplicationEntity app : approved) {
            ProductEntity.CertificationItem item = new ProductEntity.CertificationItem();
            item.setName(String.valueOf(app.getCertificationType()));
            item.setCertNo(app.getCertificateNo());
            projection.add(item);
        }

        Optional<ProductEntity> current = productRepository.findByIdIncludingDeleted(productId);
        if (current.isEmpty()) {
            log.warn("rebuildProjection.productMissing", "商品不存在，投影重建略過",
                    "product_id", String.valueOf(productId));
            return false;
        }
        if (sameProjection(current.get().getCertifications(), projection)) {
            return false;
        }
        int rows = productRepository.updateCertificationProjection(productId, projection);
        if (rows == 0) {
            log.warn("rebuildProjection.noRows", "投影覆寫影響 0 列",
                    "product_id", String.valueOf(productId));
            return false;
        }
        log.info("rebuildProjection.success", "認證公開投影已重建，approved=" + projection.size(),
                "product_id", String.valueOf(productId));
        return true;
    }

    private boolean sameProjection(List<ProductEntity.CertificationItem> a,
                                   List<ProductEntity.CertificationItem> b) {
        List<ProductEntity.CertificationItem> left = a == null ? List.of() : a;
        if (left.size() != b.size()) {
            return false;
        }
        for (int i = 0; i < b.size(); i++) {
            if (!Objects.equals(left.get(i).getName(), b.get(i).getName())
                    || !Objects.equals(left.get(i).getCertNo(), b.get(i).getCertNo())) {
                return false;
            }
        }
        return true;
    }

    @Transactional(propagation = Propagation.REQUIRED)
    public boolean approveBySystem(Long applicationId) {
        return approveBySystemInternal(applicationId, true);
    }

    private boolean holderBelongsToSeller(ProductCertificationApplicationEntity app) {
        String holderName = app.getGovVerifyPayload() == null
                ? null
                : app.getGovVerifyPayload().getHolderName();
        String reason;
        if (holderName == null || holderName.isBlank()) {
            reason = "NO_HOLDER_NAME";
        } else {
            SellerGrpcClient.HolderMatch match =
                    sellerGrpcClient.matchCertificateHolder(app.getStoreId(), holderName);
            if (match.allowsAutoApprove()) {
                return true;
            }
            reason = !match.available() ? "LOOKUP_UNAVAILABLE"
                    : !match.hasReference() ? "SELLER_HAS_NO_VERIFIED_NAME"
                    : "HOLDER_MISMATCH";
        }
        markRequiresManualReview(app, reason);
        return false;
    }

    private void markRequiresManualReview(ProductCertificationApplicationEntity app, String reason) {
        int rows = applicationRepository.markRequiresManualReview(app.getId());
        log.info("certification.autoApprove.blockedByHolderMismatch",
                "業者名稱歸屬未通過，轉人工審核: reason=" + reason
                        + " store_id=" + app.getStoreId() + " marked_rows=" + rows,
                "application_id", String.valueOf(app.getId()));
    }

    private boolean approveBySystemInternal(Long applicationId, boolean notifySeller) {
        Optional<ProductCertificationApplicationEntity> locked =
                applicationRepository.findByIdForUpdate(applicationId);
        if (locked.isEmpty()) {
            return false;
        }
        ProductCertificationApplicationEntity app = locked.get();

        if (!ProductCertificationStatus.SUBMITTED.value().equals(app.getStatus())
                || Boolean.TRUE.equals(app.getRequiresManualReview())
                || !ProductCertificationGovVerifyState.VERIFIED.value().equals(app.getGovVerifyState())
                || !ProductCertificationRules.isAutoApprovable(
                        CertificationType.fromValue(String.valueOf(app.getCertificationType())))) {
            return false;
        }

        if (!holderBelongsToSeller(app)) {
            return false;
        }

        boolean ok = approveInternal(app, app.getVersion(),
                ProductCertificationReviewAction.AUTO_APPROVE.value(),
                ProductCertificationRules.ACTOR_SYSTEM, null, null, null, null);
        if (!ok) {
            log.warn("approveBySystem.casFailed", "系統自動核准 CAS 失敗，已放棄",
                    "application_id", String.valueOf(applicationId));
            return false;
        }
        if (notifySeller) {
            publishDecidedAfterCommit(app, ProductEventType.PRODUCT_CERTIFICATION_APPROVED,
                    ProductCertificationDecidedPayload.DECIDED_BY_SYSTEM, null, null);
        }
        return true;
    }

    @Transactional
    public ProductCertificationApplicationEntity approveForAdmin(Long applicationId,
                                                                 Long expectedVersion,
                                                                 Long adminAccountId,
                                                                 String publicReason,
                                                                 String internalNote,
                                                                 String idempotencyKey) {
        return runIdempotent(idempotencyKey, adminAccountId, "ApproveProductCertificationForAdmin",
                List.of(String.valueOf(applicationId), String.valueOf(expectedVersion)),
                () -> doApproveForAdmin(applicationId, expectedVersion, adminAccountId,
                        publicReason, internalNote));
    }

    private ProductCertificationApplicationEntity doApproveForAdmin(Long applicationId,
                                                                    Long expectedVersion,
                                                                    Long adminAccountId,
                                                                    String publicReason,
                                                                    String internalNote) {
        ProductCertificationApplicationEntity app = lockForReview(applicationId, expectedVersion,
                ProductCertificationStatus.APPROVED.value());

        boolean ok = approveInternal(app, expectedVersion,
                ProductCertificationReviewAction.APPROVE.value(),
                ProductCertificationRules.ACTOR_ADMIN, adminAccountId,
                null, publicReason, internalNote);
        if (!ok) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }
        publishDecidedAfterCommit(app, ProductEventType.PRODUCT_CERTIFICATION_APPROVED,
                ProductCertificationDecidedPayload.DECIDED_BY_ADMIN, null, publicReason);
        evictAfterCommit(app.getProductId(), app.getStoreId());
        return requireFresh(applicationId);
    }

    private boolean approveInternal(ProductCertificationApplicationEntity app,
                                    Long expectedVersion,
                                    String action,
                                    String actorRole,
                                    Long actorAccountId,
                                    String reasonCode,
                                    String publicReason,
                                    String internalNote) {
        LocalDateTime now = DateTimeUtils.nowUtc();

        Optional<ProductCertificationApplicationEntity> old = applicationRepository
                .findApprovedByProductAndType(app.getProductId(), app.getCertificationType());
        if (old.isPresent() && !old.get().getId().equals(app.getId())) {
            ProductCertificationApplicationEntity superseded = old.get();
            int rows = applicationRepository.transitionToTerminalStatus(
                    List.of(superseded.getId()),
                    ProductCertificationStatus.APPROVED.value(),
                    ProductCertificationStatus.SUPERSEDED.value(),
                    now);
            if (rows > 0) {
                writeEvent(superseded, ProductCertificationReviewAction.SUPERSEDE.value(),
                        ProductCertificationStatus.APPROVED.value(),
                        ProductCertificationStatus.SUPERSEDED.value(),
                        ProductCertificationRules.ACTOR_SYSTEM, null, null, null, null,
                        superseded.getVersion() + 1);
            }
        }

        int rows = applicationRepository.casTransitionStatus(
                app.getId(), expectedVersion,
                ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationStatus.APPROVED.value(),
                now, actorAccountId, reasonCode, publicReason, internalNote);
        if (rows == 0) {
            return false;
        }

        writeEvent(app, action,
                ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationStatus.APPROVED.value(),
                actorRole, actorAccountId, reasonCode, publicReason, internalNote,
                expectedVersion + 1);

        rebuildProjection(app.getProductId());
        return true;
    }

    @Transactional
    public ProductCertificationApplicationEntity rejectForAdmin(Long applicationId,
                                                                Long expectedVersion,
                                                                Long adminAccountId,
                                                                String reasonCode,
                                                                String publicReason,
                                                                String internalNote,
                                                                String idempotencyKey) {
        return runIdempotent(idempotencyKey, adminAccountId, "RejectProductCertificationForAdmin",
                List.of(String.valueOf(applicationId), String.valueOf(expectedVersion)),
                () -> doRejectForAdmin(applicationId, expectedVersion, adminAccountId,
                        reasonCode, publicReason, internalNote));
    }

    private ProductCertificationApplicationEntity doRejectForAdmin(Long applicationId,
                                                                   Long expectedVersion,
                                                                   Long adminAccountId,
                                                                   String reasonCode,
                                                                   String publicReason,
                                                                   String internalNote) {
        requireReasonCode(reasonCode);
        ProductCertificationApplicationEntity app = lockForReview(applicationId, expectedVersion,
                ProductCertificationStatus.REJECTED.value());

        int rows = applicationRepository.casTransitionStatus(
                applicationId, expectedVersion,
                ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationStatus.REJECTED.value(),
                DateTimeUtils.nowUtc(), adminAccountId, reasonCode, publicReason, internalNote);
        if (rows == 0) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }
        writeEvent(app, ProductCertificationReviewAction.REJECT.value(),
                ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationStatus.REJECTED.value(),
                ProductCertificationRules.ACTOR_ADMIN, adminAccountId,
                reasonCode, publicReason, internalNote, expectedVersion + 1);

        rebuildProjection(app.getProductId());
        publishDecidedAfterCommit(app, ProductEventType.PRODUCT_CERTIFICATION_REJECTED,
                ProductCertificationDecidedPayload.DECIDED_BY_ADMIN, reasonCode, publicReason);
        evictAfterCommit(app.getProductId(), app.getStoreId());
        return requireFresh(applicationId);
    }

    @Transactional
    public ProductCertificationApplicationEntity revokeForAdmin(Long applicationId,
                                                                Long expectedVersion,
                                                                Long adminAccountId,
                                                                String reasonCode,
                                                                String publicReason,
                                                                String internalNote,
                                                                String idempotencyKey) {
        return runIdempotent(idempotencyKey, adminAccountId, "RevokeProductCertificationForAdmin",
                List.of(String.valueOf(applicationId), String.valueOf(expectedVersion)),
                () -> doRevokeForAdmin(applicationId, expectedVersion, adminAccountId,
                        reasonCode, publicReason, internalNote));
    }

    private ProductCertificationApplicationEntity doRevokeForAdmin(Long applicationId,
                                                                   Long expectedVersion,
                                                                   Long adminAccountId,
                                                                   String reasonCode,
                                                                   String publicReason,
                                                                   String internalNote) {
        requireReasonCode(reasonCode);
        ProductCertificationApplicationEntity app = lockForReview(applicationId, expectedVersion,
                ProductCertificationStatus.REVOKED.value());

        int rows = applicationRepository.casTransitionStatus(
                applicationId, expectedVersion,
                ProductCertificationStatus.APPROVED.value(),
                ProductCertificationStatus.REVOKED.value(),
                DateTimeUtils.nowUtc(), adminAccountId, reasonCode, publicReason, internalNote);
        if (rows == 0) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }
        writeEvent(app, ProductCertificationReviewAction.REVOKE.value(),
                ProductCertificationStatus.APPROVED.value(),
                ProductCertificationStatus.REVOKED.value(),
                ProductCertificationRules.ACTOR_ADMIN, adminAccountId,
                reasonCode, publicReason, internalNote, expectedVersion + 1);

        rebuildProjection(app.getProductId());
        publishDecidedAfterCommit(app, ProductEventType.PRODUCT_CERTIFICATION_REVOKED,
                ProductCertificationDecidedPayload.DECIDED_BY_ADMIN, reasonCode, publicReason);
        evictAfterCommit(app.getProductId(), app.getStoreId());
        return requireFresh(applicationId);
    }

    @Transactional
    public ProductCertificationApplicationEntity submitForSeller(Long productId,
                                                                 Long storeId,
                                                                 Long accountId,
                                                                 String certificationTypeValue,
                                                                 String certificateNo,
                                                                 String idempotencyKey) {
        return runIdempotent(idempotencyKey, storeId, "SubmitProductCertification",
                List.of(String.valueOf(productId), String.valueOf(certificationTypeValue),
                        String.valueOf(certificateNo)),
                () -> doSubmitForSeller(productId, storeId, accountId,
                        certificationTypeValue, certificateNo));
    }

    private ProductCertificationApplicationEntity doSubmitForSeller(Long productId,
                                                                    Long storeId,
                                                                    Long accountId,
                                                                    String certificationTypeValue,
                                                                    String certificateNo) {
        requireOwnedProduct(productId, storeId);

        String type = trimToNull(certificationTypeValue);
        if (type == null || !CodeMetaValidator.isValidValue(CertificationType.class, type)) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_TYPE_INVALID);
        }
        CertificationType certType = CertificationType.fromValue(type);
        if (certificateNo == null || certificateNo.isBlank()) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_NO_REQUIRED);
        }
        String certNo = ProductCertificationRules.normalizeCertNo(certType, certificateNo);
        if (certNo == null) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "認證編號格式不正確");
        }

        Integer typeValue = Integer.valueOf(type);

        List<ProductCertificationApplicationEntity> existing =
                applicationRepository.findByProductTypeCertNoAndStatuses(productId, typeValue, certNo,
                        List.of(ProductCertificationStatus.APPROVED.value(),
                                ProductCertificationStatus.SUBMITTED.value()));
        if (!existing.isEmpty()) {
            return existing.get(0);
        }

        boolean requiresManualReview = !applicationRepository.findByProductTypeCertNoAndStatuses(
                productId, typeValue, certNo,
                List.of(ProductCertificationStatus.REJECTED.value(),
                        ProductCertificationStatus.REVOKED.value())).isEmpty();

        supersedeOtherPendingOfSameType(productId, typeValue, certNo);

        GovSnapshot snapshot = resolveGovSnapshotFromCache(new NormalizedCertification(certType, certNo));
        Long applicationId = TsidUtil.generate();
        LocalDateTime now = DateTimeUtils.nowUtc();
        int inserted = applicationRepository.insertSubmittedIfAbsent(
                applicationId, productId, storeId, accountId, typeValue, certNo,
                ProductCertificationSource.SELLER.value(), requiresManualReview,
                snapshot.state(), snapshot.payload(), snapshot.verifiedAt(), now);
        if (inserted == 0) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_DUPLICATE_PENDING);
        }

        ProductCertificationApplicationEntity created = requireFresh(applicationId);
        writeEvent(created, ProductCertificationReviewAction.SUBMIT.value(),
                null, ProductCertificationStatus.SUBMITTED.value(),
                ProductCertificationRules.ACTOR_SELLER, accountId, null, null, null,
                created.getVersion());

        approveBySystemInternal(applicationId, false);
        publishVerifyRequestedIfPending(created, snapshot.state());
        evictAfterCommit(productId, storeId);
        return requireFresh(applicationId);
    }

    @Transactional
    public ProductCertificationApplicationEntity withdrawForSeller(Long productId,
                                                                   Long applicationId,
                                                                   Long storeId,
                                                                   Long accountId,
                                                                   Long expectedVersion,
                                                                   String idempotencyKey) {
        return runIdempotent(idempotencyKey, storeId, "WithdrawProductCertification",
                List.of(String.valueOf(productId), String.valueOf(applicationId),
                        String.valueOf(expectedVersion)),
                () -> doWithdrawForSeller(productId, applicationId, storeId, accountId, expectedVersion));
    }

    private ProductCertificationApplicationEntity doWithdrawForSeller(Long productId,
                                                                      Long applicationId,
                                                                      Long storeId,
                                                                      Long accountId,
                                                                      Long expectedVersion) {
        ProductCertificationApplicationEntity app = applicationRepository.findByIdForUpdate(applicationId)
                .orElseThrow(() -> new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND));
        if (!Objects.equals(app.getStoreId(), storeId) || !Objects.equals(app.getProductId(), productId)) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND);
        }
        if (!ProductCertificationRules.isLegalTransition(
                app.getStatus(), ProductCertificationStatus.WITHDRAWN.value())) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_STATE_INVALID);
        }
        if (expectedVersion != null && !expectedVersion.equals(app.getVersion())) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }

        String fromStatus = app.getStatus();
        long casVersion = expectedVersion != null ? expectedVersion : app.getVersion();
        int rows = applicationRepository.casTransitionStatus(
                applicationId, casVersion, fromStatus,
                ProductCertificationStatus.WITHDRAWN.value(),
                DateTimeUtils.nowUtc(), null, null, null, null);
        if (rows == 0) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }
        writeEvent(app, ProductCertificationReviewAction.WITHDRAW.value(),
                fromStatus, ProductCertificationStatus.WITHDRAWN.value(),
                ProductCertificationRules.ACTOR_SELLER, accountId, null, null, null,
                casVersion + 1);

        if (ProductCertificationStatus.APPROVED.value().equals(fromStatus)) {
            rebuildProjection(app.getProductId());
        }
        evictAfterCommit(app.getProductId(), app.getStoreId());
        return requireFresh(applicationId);
    }

    public Paged<ProductCertificationApplicationEntity> listForSeller(Long productId, Long storeId,
                                                                      String status, int page, int pageSize) {
        requireOwnedProduct(productId, storeId);
        int offset = (Math.max(page, 1) - 1) * pageSize;
        return new Paged<>(
                applicationRepository.findByProductAndStore(productId, storeId, status, pageSize, offset),
                applicationRepository.countByProductAndStore(productId, storeId, status));
    }

    public Paged<ProductCertificationApplicationEntity> listForAdmin(String status,
                                                                     Integer certificationType,
                                                                     Long storeId,
                                                                     String keyword,
                                                                     LocalDateTime submittedFrom,
                                                                     LocalDateTime submittedTo,
                                                                     int page, int pageSize) {
        int offset = (Math.max(page, 1) - 1) * pageSize;
        return new Paged<>(
                applicationRepository.findForAdmin(status, certificationType, storeId, keyword,
                        submittedFrom, submittedTo, pageSize, offset),
                applicationRepository.countForAdmin(status, certificationType, storeId, keyword,
                        submittedFrom, submittedTo));
    }

    public ProductCertificationApplicationEntity getForAdmin(Long applicationId) {
        return requireFresh(applicationId);
    }

    public Optional<ProductCertificationApplicationEntity> findCurrentApproved(
            ProductCertificationApplicationEntity app) {
        Optional<ProductCertificationApplicationEntity> approved = applicationRepository
                .findApprovedByProductAndType(app.getProductId(), app.getCertificationType());
        return approved.filter(a -> !a.getId().equals(app.getId()));
    }

    public Paged<ProductCertificationReviewEventEntity> listAuditLogs(Long applicationId,
                                                                      int page, int pageSize) {
        int offset = (Math.max(page, 1) - 1) * pageSize;
        return new Paged<>(
                reviewEventRepository.findByApplicationId(applicationId, pageSize, offset),
                reviewEventRepository.countByApplicationId(applicationId));
    }

    public ProductCertificationApplicationEntity reverifyForAdmin(Long applicationId,
                                                                  Long adminAccountId,
                                                                  String idempotencyKey) {
        return runIdempotent(idempotencyKey, adminAccountId, "ReverifyProductCertificationForAdmin",
                List.of(String.valueOf(applicationId)),
                () -> doReverifyForAdmin(applicationId));
    }

    static final long REVERIFY_COOLDOWN_SECONDS = 60;

    private static final long REVERIFY_LEASE_TTL_SECONDS = 120;

    private static final String REVERIFY_LEASE_PREFIX = "cert:reverify:lease:";

    private ProductCertificationApplicationEntity doReverifyForAdmin(Long applicationId) {
        requireCooldownElapsed(requireFresh(applicationId));

        String leaseKey = REVERIFY_LEASE_PREFIX + applicationId;
        if (!tryAcquireReverifyLease(leaseKey)) {
            throw cooldownException("另一個查驗正在進行中");
        }
        try {
            return runVerify(applicationId, true);
        } finally {
            releaseReverifyLease(leaseKey);
        }
    }

    private void requireCooldownElapsed(ProductCertificationApplicationEntity app) {
        LocalDateTime lastVerifiedAt = app.getGovVerifiedAt();
        if (lastVerifiedAt == null) {
            return;
        }
        long elapsed = Math.max(0, ChronoUnit.SECONDS.between(lastVerifiedAt, DateTimeUtils.nowUtc()));
        if (elapsed >= REVERIFY_COOLDOWN_SECONDS) {
            return;
        }
        String when = elapsed == 0
                ? "剛剛查驗過"
                : String.format("剛在 %d 秒前查驗過", elapsed);
        throw cooldownException(String.format("%s，約 %d 秒後可再試",
                when, REVERIFY_COOLDOWN_SECONDS - elapsed));
    }

    private ProductBusinessException cooldownException(String reason) {
        return new ProductBusinessException(GrpcResponseCode.CERT_REVERIFY_COOLDOWN,
                String.format(GrpcResponseCode.CERT_REVERIFY_COOLDOWN.message(),
                        reason, REVERIFY_COOLDOWN_SECONDS));
    }

    private boolean tryAcquireReverifyLease(String leaseKey) {
        try {
            return Boolean.TRUE.equals(redisTemplate.opsForValue().setIfAbsent(
                    leaseKey, "1", REVERIFY_LEASE_TTL_SECONDS, TimeUnit.SECONDS));
        } catch (DataAccessException e) {
            log.warn("reverifyLease.unavailable",
                    "Redis 失聯，重新查驗租約略過（gov_verified_at 冷卻仍生效）: " + e.getMessage());
            return true;
        }
    }

    private void releaseReverifyLease(String leaseKey) {
        try {
            redisTemplate.delete(leaseKey);
        } catch (DataAccessException e) {
            log.warn("reverifyLease.releaseFailed", "重新查驗租約釋放失敗: " + e.getMessage());
        }
    }

    public ProductCertificationApplicationEntity runBackgroundVerify(Long applicationId) {
        return runVerify(applicationId, false);
    }

    private ProductCertificationApplicationEntity runVerify(Long applicationId, boolean forceRefresh) {
        ProductCertificationApplicationEntity app = requireFresh(applicationId);
        CertificationType certType = CertificationType.fromValue(String.valueOf(app.getCertificationType()));

        GovSnapshot snapshot;
        if (!CertificationTypeRules.isVerifiable(certType)) {
            snapshot = new GovSnapshot(ProductCertificationGovVerifyState.UNSUPPORTED.value(),
                    null, DateTimeUtils.nowUtc());
        } else {
            snapshot = runGovVerify(certType, app.getCertificateNo(), forceRefresh);
        }

        int rows = applicationRepository.casUpdateGovVerifyResult(
                applicationId, app.getVersion(), snapshot.state(), snapshot.payload(), snapshot.verifiedAt());
        if (rows == 0) {
            log.warn("runVerify.casFailed", "查驗結果回寫時版本已變，略過回寫",
                    "application_id", String.valueOf(applicationId));
        }
        return requireFresh(applicationId);
    }

    private GovSnapshot runGovVerify(CertificationType certType, String certNo, boolean forceRefresh) {
        LocalDateTime now = DateTimeUtils.nowUtc();
        try {
            GovCertificationService.GovVerifyResult result = forceRefresh
                    ? govCertificationService.verifyDetailedForceRefresh(certNo, certType)
                    : govCertificationService.verifyDetailedForBackground(certNo, certType);
            return toSnapshot(result);
        } catch (GovCertificationService.GovApiUnavailableException
                 | GovCertificationService.GovApiResponseException e) {
            log.warn("runGovVerify.govUnavailable", "政府查驗服務不可用: " + e.getMessage());
            return new GovSnapshot(ProductCertificationGovVerifyState.UNAVAILABLE.value(), null, now);
        } catch (RuntimeException e) {
            log.error("runGovVerify.govFailed", "政府查驗呼叫失敗: " + e.getMessage(), e);
            return new GovSnapshot(ProductCertificationGovVerifyState.UNAVAILABLE.value(), null, now);
        }
    }

    private GovSnapshot resolveGovSnapshotFromCache(NormalizedCertification cert) {
        LocalDateTime now = DateTimeUtils.nowUtc();
        if (!CertificationTypeRules.isVerifiable(cert.type())) {
            return new GovSnapshot(ProductCertificationGovVerifyState.UNSUPPORTED.value(), null, now);
        }
        GovCertificationService.GovVerifyResult cached =
                govCertificationService.readCachedResult(cert.certNo(), cert.type());
        if (cached == null) {
            return new GovSnapshot(ProductCertificationGovVerifyState.PENDING.value(), null, null);
        }
        return toSnapshot(cached);
    }

    private GovSnapshot toSnapshot(GovCertificationService.GovVerifyResult result) {
        String state = switch (result.validity()) {
            case VALID -> ProductCertificationGovVerifyState.VERIFIED.value();
            case NOT_FOUND -> ProductCertificationGovVerifyState.NOT_FOUND.value();
            case EXPIRED, TERMINATED, SUSPENDED -> ProductCertificationGovVerifyState.EXPIRED.value();
            case UNKNOWN -> ProductCertificationGovVerifyState.UNAVAILABLE.value();
        };
        LocalDateTime verifiedAt;
        try {
            verifiedAt = result.queriedAt() == null || result.queriedAt().isBlank()
                    ? DateTimeUtils.nowUtc()
                    : DateTimeUtils.parseIso8601(result.queriedAt());
        } catch (RuntimeException e) {
            verifiedAt = DateTimeUtils.nowUtc();
        }
        return new GovSnapshot(state, toPayload(result), verifiedAt);
    }

    private GovVerifyPayload toPayload(GovCertificationService.GovVerifyResult result) {
        GovVerifyPayload payload = new GovVerifyPayload();
        payload.setCertType(result.certType());
        payload.setCertNo(result.certNo());
        payload.setQueriedAt(result.queriedAt());
        payload.setFound(result.found());
        payload.setValidity(result.validity() == null ? null : result.validity().name());
        payload.setStatusRaw(result.statusRaw());
        payload.setExpiresOn(result.expiresOn());
        payload.setHolderName(result.holderName());
        payload.setHolderAddress(result.holderAddress());
        payload.setIssuerName(result.issuerName());
        payload.setProductSummary(result.productSummary());
        payload.setMatchedCount(result.matchedCount());
        if (result.rawExcerpt() != null) {
            try {
                payload.setRawExcerptJson(objectMapper.writeValueAsString(result.rawExcerpt()));
            } catch (RuntimeException | com.fasterxml.jackson.core.JsonProcessingException e) {
                log.warn("toPayload.excerptSerializeFailed",
                        "政府查驗 rawExcerpt 序列化失敗，僅略過該欄: " + e.getMessage());
            }
        }
        return payload;
    }

    private ProductCertificationApplicationEntity runIdempotent(
            String idempotencyKey, Long subjectId, String endpoint, Object requestSignature,
            Supplier<ProductCertificationApplicationEntity> action) {
        if (idempotencyKey == null || idempotencyKey.isBlank()) {
            log.warn("runIdempotent.missingKey", "未帶 idempotency_key，直接執行", "endpoint", endpoint);
            return action.get();
        }
        String requestHash = idempotencyService.calculateHash(requestSignature);
        Optional<CertificationApplicationRefDTO> cached = idempotencyService.acquireLock(
                idempotencyKey, subjectId, endpoint, requestHash, CertificationApplicationRefDTO.class);
        if (cached.isPresent() && cached.get().applicationId() != null) {
            log.info("runIdempotent.replay", "冪等重放，重讀當前狀態", "endpoint", endpoint);
            return requireFresh(Long.parseLong(cached.get().applicationId()));
        }
        try {
            ProductCertificationApplicationEntity result = action.get();
            idempotencyService.markSucceeded(idempotencyKey, subjectId,
                    new CertificationApplicationRefDTO(String.valueOf(result.getId())));
            return result;
        } catch (RuntimeException e) {
            idempotencyService.markFailed(idempotencyKey, subjectId);
            throw e;
        }
    }

    private ProductCertificationApplicationEntity lockForReview(Long applicationId,
                                                                Long expectedVersion,
                                                                String toStatus) {
        ProductCertificationApplicationEntity app = applicationRepository.findByIdForUpdate(applicationId)
                .orElseThrow(() -> new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND));
        if (!ProductCertificationRules.isLegalTransition(app.getStatus(), toStatus)) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_STATE_INVALID);
        }
        if (expectedVersion == null || !expectedVersion.equals(app.getVersion())) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT);
        }
        return app;
    }

    private void requireReasonCode(String reasonCode) {
        if (reasonCode == null || reasonCode.isBlank()) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_REVIEW_REASON_REQUIRED);
        }
        CodeMetaValidator.requireValidValue(
                ProductCertificationRejectReason.class, reasonCode, "reasonCode");
    }

    private void requireOwnedProduct(Long productId, Long storeId) {
        if (productRepository.findByIdAndStoreId(productId, storeId).isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.PRODUCT_NOT_FOUND);
        }
    }

    private ProductCertificationApplicationEntity requireFresh(Long applicationId) {
        return applicationRepository.findById(applicationId)
                .orElseThrow(() -> new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND));
    }

    public int withdrawSubmittedOnProductDeleted(Long productId) {
        List<ProductCertificationApplicationEntity> pending =
                applicationRepository.lockSubmittedByProductId(productId);
        if (pending.isEmpty()) {
            return 0;
        }
        LocalDateTime now = DateTimeUtils.nowUtc();
        int withdrawn = 0;
        for (ProductCertificationApplicationEntity app : pending) {
            int rows = applicationRepository.transitionToTerminalStatus(
                    List.of(app.getId()),
                    ProductCertificationStatus.SUBMITTED.value(),
                    ProductCertificationStatus.WITHDRAWN.value(),
                    now);
            if (rows > 0) {
                writeEvent(app, ProductCertificationReviewAction.WITHDRAW.value(),
                        ProductCertificationStatus.SUBMITTED.value(),
                        ProductCertificationStatus.WITHDRAWN.value(),
                        ProductCertificationRules.ACTOR_SYSTEM, null,
                        null, null, "商品已軟刪除，連帶停止該商品的認證宣稱（#2820）",
                        app.getVersion() + 1);
                withdrawn++;
            }
        }
        log.info("ProductCertificationApplicationService.withdrawSubmittedOnProductDeleted.success",
                "商品軟刪連帶撤回待審申請，product_id=" + productId + "，withdrawn=" + withdrawn);
        return withdrawn;
    }

    private void writeEvent(ProductCertificationApplicationEntity app,
                            String action, String fromStatus, String toStatus,
                            String actorRole, Long actorAccountId,
                            String reasonCode, String publicReason, String internalNote,
                            Long applicationVersion) {
        ProductCertificationReviewEventEntity event = new ProductCertificationReviewEventEntity();
        event.setApplicationId(app.getId());
        event.setAction(action);
        event.setFromStatus(fromStatus);
        event.setToStatus(toStatus);
        event.setActorRole(actorRole);
        event.setActorAccountId(actorAccountId);
        event.setCertificationType(app.getCertificationType());
        event.setCertificateNo(app.getCertificateNo());
        event.setReasonCode(reasonCode);
        event.setPublicReason(publicReason);
        event.setInternalNote(internalNote);
        event.setApplicationVersion(applicationVersion);
        event.setTraceId(currentTraceId());
        reviewEventRepository.insert(event);
    }

    private String currentTraceId() {
        String traceId = MDC.get(ObsKeys.TRACE_ID);
        return traceId == null || traceId.isBlank() ? null : traceId;
    }

    private void publishVerifyRequestedIfPending(ProductCertificationApplicationEntity app,
                                                 String govVerifyState) {
        if (!ProductCertificationGovVerifyState.PENDING.value().equals(govVerifyState)) {
            return;
        }
        eventPublisher.publishCertificationVerifyRequested(new ProductCertificationVerifyRequestedPayload(
                IdGenerator.uuidV4Lower(),
                ProductEventType.PRODUCT_CERTIFICATION_VERIFY_REQUESTED.value(),
                String.valueOf(app.getId()),
                String.valueOf(app.getProductId()),
                String.valueOf(app.getStoreId()),
                String.valueOf(app.getCertificationType()),
                app.getCertificateNo(),
                Boolean.TRUE.equals(app.getRequiresManualReview()),
                DateTimeUtils.formatIso8601(DateTimeUtils.nowUtc())));
    }

    private void publishDecidedAfterCommit(ProductCertificationApplicationEntity app,
                                           ProductEventType eventType,
                                           String decidedBy,
                                           String reasonCode,
                                           String publicReason) {
        long sellerAccountId = sellerGrpcClient.getSellerMetaOrThrow(app.getStoreId()).getAccountId();
        String productName = productRepository.findByIdIncludingDeleted(app.getProductId())
                .map(ProductEntity::getName)
                .orElse("");
        if (productName == null) {
            productName = "";
        }

        ProductCertificationDecidedPayload payload = new ProductCertificationDecidedPayload(
                IdGenerator.uuidV4Lower(),
                eventType.value(),
                String.valueOf(app.getId()),
                String.valueOf(app.getProductId()),
                productName,
                String.valueOf(app.getStoreId()),
                String.valueOf(sellerAccountId),
                String.valueOf(app.getCertificationType()),
                app.getCertificateNo(),
                decidedBy,
                reasonCode,
                publicReason,
                DateTimeUtils.formatIso8601(DateTimeUtils.nowUtc()));

        switch (eventType) {
            case PRODUCT_CERTIFICATION_APPROVED -> eventPublisher.publishCertificationApproved(payload);
            case PRODUCT_CERTIFICATION_REJECTED -> eventPublisher.publishCertificationRejected(payload);
            case PRODUCT_CERTIFICATION_REVOKED -> eventPublisher.publishCertificationRevoked(payload);
            default -> throw new IllegalArgumentException("非認證裁決事件: " + eventType);
        }
    }

    private void evictAfterCommit(Long productId, Long storeId) {
        if (!TransactionSynchronizationManager.isSynchronizationActive()) {
            doEvict(productId, storeId);
            return;
        }
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                doEvict(productId, storeId);
            }
        });
    }

    private void doEvict(Long productId, Long storeId) {
        try {
            cacheService.evictProductDetail(String.valueOf(productId));
            cacheService.evictProductListForWrite(storeId);
            revalidationService.revalidateProduct(productId);
        } catch (RuntimeException e) {
            log.warn("evictAfterCommit.failed", "認證裁決後清快取失敗: " + e.getMessage(),
                    "product_id", String.valueOf(productId));
        }
    }

    private static String trimToNull(String value) {
        if (value == null) {
            return null;
        }
        String trimmed = value.trim();
        return trimmed.isEmpty() ? null : trimmed;
    }

    private record NormalizedCertification(CertificationType type, String certNo) {
    }

    private record GovSnapshot(String state, GovVerifyPayload payload, LocalDateTime verifiedAt) {
    }

}
