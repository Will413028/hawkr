package io.github.will413028.hawkr.aftersales.service;

import io.github.will413028.hawkr.aftersales.config.AfterSalesProperties;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleAppealEventEntity;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleCaseEntity;
import io.github.will413028.hawkr.aftersales.entity.AfterSalePlatformDecisionEntity;
import io.github.will413028.hawkr.aftersales.entity.AfterSaleResolutionEntity;
import io.github.will413028.hawkr.aftersales.exception.AfterSalesBusinessException;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleAppealEventMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleCaseMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSalePlatformDecisionMapper;
import io.github.will413028.hawkr.aftersales.mapper.AfterSaleResolutionMapper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAppealEventType;
import io.github.will413028.hawkr.common.utils.code.AfterSaleAppealState;
import io.github.will413028.hawkr.common.utils.code.AfterSaleCaseStatus;
import io.github.will413028.hawkr.common.utils.code.AfterSaleResolutionType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import lombok.Data;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Set;

@Service
@RequiredArgsConstructor
public class AfterSaleAppealService {
    private static final ObsLogger log = ObsLogger.forClass(AfterSaleAppealService.class);

    private static final String APPEAL_STATE_FILTER_ALL = "all";

    private static final Set<String> APPEAL_STATE_FILTER_VALUES = Set.of(
            AfterSaleAppealState.APPEALED.value(),
            AfterSaleAppealState.INVESTIGATING.value(),
            AfterSaleAppealState.RESOLVED.value());

    private final AfterSaleCaseMapper caseMapper;
    private final AfterSaleCaseService caseService;
    private final AfterSaleAppealEventMapper appealEventMapper;
    private final AfterSalePlatformDecisionMapper platformDecisionMapper;
    private final AfterSaleResolutionMapper resolutionMapper;
    private final EvidenceService evidenceService;
    private final AfterSalesEventPublisher eventPublisher;
    private final AfterSalesProperties properties;

    @Transactional
    public String submitAppeal(Long buyerId, String caseNo, String reason,
                                String description, List<String> evidencePhotoTokens) {
        caseService.getCaseForBuyer(buyerId, caseNo);

        AfterSaleCaseEntity caseEntity = caseMapper.selectByCaseNoForUpdate(caseNo);
        if (caseEntity == null) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_NOT_FOUND);
        }

        if (!isAppealableStatus(caseEntity.getStatus())) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_APPEAL_NOT_APPEALABLE);
        }

        if (!AfterSaleAppealState.NONE.value().equals(nvl(caseEntity.getAppealState()))) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_APPEAL_ALREADY_SUBMITTED);
        }

        LocalDateTime now = DateTimeUtils.nowUtc();
        LocalDateTime deadline = computeAppealDeadline(caseEntity);
        if (deadline == null || now.isAfter(deadline)) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_APPEAL_DEADLINE_EXCEEDED);
        }

        int maxEvidence = properties.getAppeal().getMaxEvidenceCount();
        int tokenCount = evidencePhotoTokens == null ? 0 : evidencePhotoTokens.size();
        if (tokenCount > maxEvidence) {
            throw new IllegalArgumentException(
                    String.format("申訴證據照片超過上限（最多 %d 張）", maxEvidence));
        }

        if (tokenCount > 0) {
            evidenceService.finalizeAndInsert(caseNo, buyerId, evidencePhotoTokens,
                    io.github.will413028.hawkr.common.utils.code.AfterSaleEvidenceType.PHOTO.value());
        }

        int affected = caseMapper.markAppealed(caseNo, now, reason, description);
        if (affected != 1) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_CASE_UNDER_APPEAL);
        }

        AfterSaleAppealEventEntity event = new AfterSaleAppealEventEntity();
        event.setCaseNo(caseNo);
        event.setEventType(AfterSaleAppealEventType.APPEAL_SUBMITTED.value());
        event.setActorType("BUYER");
        event.setActorId(buyerId);
        event.setLabel("申訴提交");
        event.setDescription(description == null || description.isBlank()
                ? "買家提交申訴：" + nvl(reason)
                : "買家提交申訴：" + reason + "；" + description);
        appealEventMapper.insert(event);

        eventPublisher.publishAppealSubmitted(caseNo, caseEntity.getOrderNo(),
                caseEntity.getBuyerId(), caseEntity.getStoreId(), reason);

        log.info("AfterSaleAppealService.submitAppeal.success",
                "申訴提交成功, reason=" + reason, "caseNo", caseNo);
        return caseNo;
    }

    public ArbitrationResult getArbitration(Long buyerId, String caseNo) {
        AfterSaleCaseEntity caseEntity = caseService.getCaseForBuyer(buyerId, caseNo);
        return buildArbitration(caseEntity);
    }

    public ArbitrationResult getSellerArbitration(Long storeId, String caseNo) {
        AfterSaleCaseEntity caseEntity = caseService.getCaseForSeller(storeId, caseNo);
        return buildArbitration(caseEntity);
    }

    private ArbitrationResult buildArbitration(AfterSaleCaseEntity caseEntity) {
        if (AfterSaleAppealState.NONE.value().equals(nvl(caseEntity.getAppealState()))) {
            throw new AfterSalesBusinessException(GrpcResponseCode.AFTERSALE_CASE_NOT_UNDER_APPEAL);
        }

        List<AfterSaleAppealEventEntity> events =
                appealEventMapper.selectByCaseNoOrderByCreatedAt(caseEntity.getCaseNo());

        AfterSalePlatformDecisionEntity decision = null;
        if (AfterSaleAppealState.RESOLVED.value().equals(caseEntity.getAppealState())) {
            decision = platformDecisionMapper.selectByCaseNo(caseEntity.getCaseNo());
        }

        ArbitrationResult result = new ArbitrationResult();
        result.setAppealState(caseEntity.getAppealState());
        result.setEvents(events);
        result.setDecision(decision);
        return result;
    }

    public AppealListResult listAppealsForAdmin(String appealStateFilter, int page, int pageSize) {
        int defaultPageSize = properties.getAppeal().getDefaultPageSize();
        int maxPageSize = properties.getAppeal().getMaxPageSize();
        int p = page <= 0 ? 1 : page;
        int ps = pageSize <= 0 ? defaultPageSize : Math.min(pageSize, maxPageSize);

        String appealStateValue = resolveAppealStateFilter(appealStateFilter);
        long total = caseMapper.countAppealsForAdmin(appealStateValue);
        List<AfterSaleCaseEntity> records = caseMapper.selectAppealsForAdmin(
                appealStateValue, ps, (p - 1) * ps);

        AppealListResult result = new AppealListResult();
        result.setRecords(records);
        result.setTotal(total);
        result.setPage(p);
        result.setPageSize(ps);
        return result;
    }

    private String resolveAppealStateFilter(String filter) {
        if (filter == null || filter.isBlank()) {
            return AfterSaleAppealState.APPEALED.value();
        }
        if (APPEAL_STATE_FILTER_ALL.equals(filter)) {
            return null;
        }
        if (APPEAL_STATE_FILTER_VALUES.contains(filter)) {
            return filter;
        }
        throw new IllegalArgumentException("invalid appeal_state filter: " + filter);
    }

    public boolean canAppeal(AfterSaleCaseEntity caseEntity) {
        if (!isAppealableStatus(caseEntity.getStatus())) {
            return false;
        }
        if (!AfterSaleAppealState.NONE.value().equals(nvl(caseEntity.getAppealState()))) {
            return false;
        }
        LocalDateTime deadline = computeAppealDeadline(caseEntity);
        if (deadline == null) {
            return false;
        }
        return !DateTimeUtils.nowUtc().isAfter(deadline);
    }

    public LocalDateTime computeAppealDeadline(AfterSaleCaseEntity caseEntity) {
        return AppealDeadlineRules.computeDeadline(caseEntity, properties.getAppeal().getDeadlineHours());
    }

    private boolean isAppealableStatus(String status) {
        return AfterSaleCaseStatus.REJECTED.value().equals(status)
                || AfterSaleCaseStatus.AUTO_COMPLETED_RETURN_PENDING_TIMEOUT.value().equals(status);
    }

    private static String nvl(String s) {
        return s == null ? AfterSaleAppealState.NONE.value() : s;
    }

    public AppealDetailForAdminResult getAppealDetailForAdmin(String caseNo) {
        AfterSaleCaseEntity caseEntity = caseService.getCase(caseNo);

        AppealDetailForAdminResult result = new AppealDetailForAdminResult();
        result.setCaseEntity(caseEntity);

        String appealState = caseEntity.getAppealState();
        if (appealState != null && !AfterSaleAppealState.NONE.value().equals(appealState)) {
            result.setAppealEvents(appealEventMapper.selectByCaseNoOrderByCreatedAt(caseNo));
            if (AfterSaleAppealState.RESOLVED.value().equals(appealState)) {
                result.setDecision(platformDecisionMapper.selectByCaseNo(caseNo));
            }
        }

        AfterSaleResolutionEntity latestReject = resolutionMapper.selectLatestRejectByCaseNo(
                caseNo, AfterSaleResolutionType.REJECT.value());
        result.setLatestRejectResolution(latestReject);

        return result;
    }

    @Data
    public static class ArbitrationResult {
        private String appealState;
        private List<AfterSaleAppealEventEntity> events;
        private AfterSalePlatformDecisionEntity decision;
    }

    @Data
    public static class AppealListResult {
        private List<AfterSaleCaseEntity> records;
        private long total;
        private int page;
        private int pageSize;
    }

    @Data
    public static class AppealDetailForAdminResult {
        private AfterSaleCaseEntity caseEntity;
        private List<AfterSaleAppealEventEntity> appealEvents;
        private AfterSalePlatformDecisionEntity decision;
        private AfterSaleResolutionEntity latestRejectResolution;
    }
}
