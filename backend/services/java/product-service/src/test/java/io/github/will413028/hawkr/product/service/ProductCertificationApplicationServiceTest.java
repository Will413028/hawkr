package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationGovVerifyState;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationReviewAction;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationSource;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationStatus;
import io.github.will413028.hawkr.product.dto.response.CertificationApplicationRefDTO;
import io.github.will413028.hawkr.product.dto.response.CertificationWarningDTO;
import io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity;
import io.github.will413028.hawkr.product.entity.ProductCertificationReviewEventEntity;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.repository.ProductCertificationApplicationRepository;
import io.github.will413028.hawkr.product.repository.ProductCertificationReviewEventRepository;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.MethodSource;
import org.mockito.ArgumentCaptor;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.stream.Stream;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class ProductCertificationApplicationServiceTest {
    private static final Long PRODUCT_ID = 843856384063471755L;
    private static final Long STORE_ID = 2685914682L;
    private static final Long ACCOUNT_ID = 2685914682L;
    private static final Long SELLER_ACCOUNT_ID = 9002685914682L;
    private static final int ORGANIC = 3701;
    private static final String CERT_A = "1-009-300022";
    private static final String CERT_B = "1-009-300099";
    private static final Long HOLDER_APP_ID = 55L;
    private static final String HOLDER_NAME = "○○農場";

    @Mock ProductCertificationApplicationRepository applicationRepository;
    @Mock ProductCertificationReviewEventRepository reviewEventRepository;
    @Mock ProductRepository productRepository;
    @Mock GovCertificationService govCertificationService;
    @Mock ProductCacheService cacheService;
    @Mock ProductRevalidationService revalidationService;
    @Mock IdempotencyService idempotencyService;
    @Mock io.github.will413028.hawkr.product.mq.ProductEventPublisher eventPublisher;
    @Mock io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient sellerGrpcClient;
    @Mock org.springframework.data.redis.core.StringRedisTemplate redisTemplate;
    @Mock org.springframework.data.redis.core.ValueOperations<String, String> redisValueOps;

    ProductCertificationApplicationService service;

    @BeforeAll
    static void initTsid() {
        try {
            TsidUtil.init(200, 0);
        } catch (IllegalStateException ignored) {
        }
    }

    @BeforeEach
    void setUp() {
        service = new ProductCertificationApplicationService(
                applicationRepository, reviewEventRepository, productRepository,
                govCertificationService, cacheService, revalidationService, idempotencyService,
                new ObjectMapper(), eventPublisher, sellerGrpcClient, redisTemplate);
        when(redisTemplate.opsForValue()).thenReturn(redisValueOps);
        when(redisValueOps.setIfAbsent(anyString(), anyString(), anyLong(), any())).thenReturn(true);
        stubEmptyRepository();
        when(govCertificationService.readCachedResult(anyString(), any())).thenReturn(null);
        when(sellerGrpcClient.getSellerMetaOrThrow(anyLong()))
                .thenReturn(io.github.will413028.hawkr.seller.grpc.SellerMeta.newBuilder()
                        .setAccountId(SELLER_ACCOUNT_ID)
                        .setStoreId(String.valueOf(STORE_ID))
                        .build());
    }

    private void stubEmptyRepository() {
        when(applicationRepository.findByProductTypeCertNoAndStatuses(anyLong(), anyInt(), anyString(), any()))
                .thenReturn(List.of());
        when(applicationRepository.lockSubmittedByProductAndTypeExceptCertNo(anyLong(), anyInt(), anyString()))
                .thenReturn(List.of());
        when(applicationRepository.lockApprovedByProductExcludingTypes(anyLong(), any()))
                .thenReturn(List.of());
        when(applicationRepository.findApprovedByProductId(anyLong())).thenReturn(List.of());
        when(applicationRepository.findApprovedByProductAndType(anyLong(), anyInt())).thenReturn(Optional.empty());
        when(applicationRepository.insertSubmittedIfAbsent(any(), any(), any(), any(), any(), any(),
                any(), anyBooleanArg(), any(), any(), any(), any())).thenReturn(1);
        when(productRepository.findByIdIncludingDeleted(anyLong()))
                .thenReturn(Optional.of(productWithProjection()));
        when(productRepository.updateCertificationProjection(anyLong(), any())).thenReturn(1);
        when(idempotencyService.acquireLock(anyString(), any(), anyString(), any(), any()))
                .thenReturn(Optional.empty());
        when(applicationRepository.findById(anyLong())).thenAnswer(inv ->
                Optional.of(application(inv.getArgument(0), ORGANIC, CERT_A,
                        ProductCertificationStatus.SUBMITTED.value(), 0L)));
    }

    private static boolean anyBooleanArg() {
        return org.mockito.ArgumentMatchers.anyBoolean();
    }

    @Nested
    @DisplayName("§6.3 Step 0：effectiveUpdate 閘門")
    class Step0Gate {
        @Test
        @DisplayName("旗標 false ＋ 未帶認證 ⇒ 一筆都不能動（既有 APPROVED 不得被撤回）")
        void partialUpdateMustNotTouchAnyCertification() {
            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(
                    syncCommand(false, null));

            assertTrue(warnings.isEmpty());
            verify(applicationRepository, never()).lockApprovedByProductExcludingTypes(anyLong(), any());
            verify(applicationRepository, never()).transitionToTerminalStatus(any(), anyString(), anyString(), any());
            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(), any(),
                    any(), any(), anyBooleanArg(), any(), any(), any(), any());
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }

        @Test
        @DisplayName("旗標 false ＋ 空清單（新 client 送空但沒設旗標）⇒ 同樣一筆都不能動")
        void emptyListWithoutFlagMustNotTouchAnyCertification() {
            service.syncFromProductWrite(syncCommand(false, List.of()));

            verify(applicationRepository, never()).lockApprovedByProductExcludingTypes(anyLong(), any());
        }

        @Test
        @DisplayName("旗標 false ＋ 認證非空（舊 App）⇒ 仍然要建立申請")
        void legacyClientWithoutFlagStillCreatesApplication() {
            service.syncFromProductWrite(syncCommand(false, List.of(input(ORGANIC, CERT_A))));

            verify(applicationRepository).insertSubmittedIfAbsent(
                    any(), eq(PRODUCT_ID), eq(STORE_ID), eq(null), eq(ORGANIC), eq(CERT_A),
                    eq(ProductCertificationSource.SELLER.value()), eq(false),
                    eq(ProductCertificationGovVerifyState.PENDING.value()), any(), any(), any());
        }

        @Test
        @DisplayName("旗標 true ＋ 空陣列 ⇒ 這是唯一合法的『清空』，既有 APPROVED 轉 WITHDRAWN ＋ 重建投影")
        void explicitClearWithdrawsApprovedAndRebuildsProjection() {
            ProductCertificationApplicationEntity approved = application(11L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 3L);
            when(productRepository.findByIdIncludingDeleted(PRODUCT_ID))
                    .thenReturn(Optional.of(productWithProjection(ORGANIC, CERT_A)));
            when(applicationRepository.lockApprovedByProductExcludingTypes(eq(PRODUCT_ID), eq(List.of())))
                    .thenReturn(List.of(approved));
            when(applicationRepository.transitionToTerminalStatus(eq(List.of(11L)),
                    eq(ProductCertificationStatus.APPROVED.value()),
                    eq(ProductCertificationStatus.WITHDRAWN.value()), any())).thenReturn(1);

            service.syncFromProductWrite(syncCommand(true, List.of()));

            verify(applicationRepository).transitionToTerminalStatus(eq(List.of(11L)),
                    eq(ProductCertificationStatus.APPROVED.value()),
                    eq(ProductCertificationStatus.WITHDRAWN.value()), any());
            assertEquals(ProductCertificationReviewAction.WITHDRAW.value(),
                    capturedEvents().get(0).getAction());
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), any());
        }
    }

    @Nested
    @DisplayName("§6.4 換號：舊號碼保持公開到新號碼核准為止")
    class CertificateNumberSwap {
        @Test
        @DisplayName("送出同 type 的新號碼 B ⇒ 舊的 A 仍是 APPROVED、投影不動")
        void submittingNewNumberKeepsOldApprovedPublic() {
            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_B))));

            verify(applicationRepository).lockApprovedByProductExcludingTypes(PRODUCT_ID, List.of(ORGANIC));
            verify(applicationRepository, never()).transitionToTerminalStatus(any(),
                    eq(ProductCertificationStatus.APPROVED.value()), anyString(), any());
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }

        @Test
        @DisplayName("B 核准後 ⇒ 投影只剩 B，A 轉 SUPERSEDED 且留下稽核事件")
        void approvingNewNumberSupersedesOldAndProjectsOnlyNew() {
            ProductCertificationApplicationEntity oldApproved = application(11L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 3L);
            ProductCertificationApplicationEntity pending = application(22L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);

            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(pending));
            when(applicationRepository.findApprovedByProductAndType(PRODUCT_ID, ORGANIC))
                    .thenReturn(Optional.of(oldApproved));
            when(applicationRepository.transitionToTerminalStatus(eq(List.of(11L)), anyString(), anyString(), any()))
                    .thenReturn(1);
            when(applicationRepository.casTransitionStatus(eq(22L), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.APPROVED.value(), 1L)));
            when(applicationRepository.findById(22L)).thenReturn(Optional.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.APPROVED.value(), 1L)));

            service.approveForAdmin(22L, 0L, 999L, null, null, "idem-approve");

            ArgumentCaptor<List<ProductEntity.CertificationItem>> captor = projectionCaptor();
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), captor.capture());
            assertEquals(1, captor.getValue().size());
            assertEquals(CERT_B, captor.getValue().get(0).getCertNo(),
                    "投影必須只剩新號碼；舊號碼已被 SUPERSEDE");

            List<ProductCertificationReviewEventEntity> events = capturedEvents();
            assertTrue(events.stream().anyMatch(e ->
                            ProductCertificationReviewAction.SUPERSEDE.value().equals(e.getAction())),
                    "被換掉的那一筆必須留下 SUPERSEDE 事件，否則賣家的申請憑空消失且查不到是誰動的");
            assertTrue(events.stream().anyMatch(e ->
                    ProductCertificationReviewAction.APPROVE.value().equals(e.getAction())));
        }
    }

    @Nested
    @DisplayName("§6.6 核准交易：① SUPERSEDE 必須在 ② APPROVE 之前")
    class ApproveOrdering {
        @Test
        @DisplayName("先把舊 APPROVED 轉 SUPERSEDED，再把本筆轉 APPROVED")
        void supersedeMustHappenBeforeApprove() {
            ProductCertificationApplicationEntity oldApproved = application(11L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 3L);
            ProductCertificationApplicationEntity pending = application(22L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);

            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(pending));
            when(applicationRepository.findApprovedByProductAndType(PRODUCT_ID, ORGANIC))
                    .thenReturn(Optional.of(oldApproved));
            when(applicationRepository.transitionToTerminalStatus(eq(List.of(11L)), anyString(), anyString(), any()))
                    .thenReturn(1);
            when(applicationRepository.casTransitionStatus(eq(22L), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findById(22L)).thenReturn(Optional.of(pending));

            service.approveForAdmin(22L, 0L, 999L, null, null, "idem-approve");

            InOrder inOrder = org.mockito.Mockito.inOrder(applicationRepository);
            inOrder.verify(applicationRepository).transitionToTerminalStatus(
                    eq(List.of(11L)),
                    eq(ProductCertificationStatus.APPROVED.value()),
                    eq(ProductCertificationStatus.SUPERSEDED.value()),
                    any());
            inOrder.verify(applicationRepository).casTransitionStatus(eq(22L), eq(0L),
                    eq(ProductCertificationStatus.SUBMITTED.value()),
                    eq(ProductCertificationStatus.APPROVED.value()),
                    any(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("expectedVersion 不符 ⇒ 拋 3026 讓交易 rollback（不得走 onNext + code 的既有慣例）")
        void staleExpectedVersionThrowsSoTransactionRollsBack() {
            ProductCertificationApplicationEntity pending = application(22L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 5L);
            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(pending));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.approveForAdmin(22L, 2L, 999L, null, null, "idem-approve"));
            assertEquals(GrpcResponseCode.CERT_APPLICATION_VERSION_CONFLICT.code(), e.code());
            verify(applicationRepository, never()).transitionToTerminalStatus(any(), anyString(), anyString(), any());
        }

        @Test
        @DisplayName("終態不得再被核准 ⇒ 3027")
        void terminalStatusCannotBeApproved() {
            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.REJECTED.value(), 1L)));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.approveForAdmin(22L, 1L, 999L, null, null, "idem-approve"));
            assertEquals(GrpcResponseCode.CERT_APPLICATION_STATE_INVALID.code(), e.code());
        }
    }

    @Nested
    @DisplayName("§7.2 投影重建的四個觸發點")
    class ProjectionTriggers {
        @Test
        @DisplayName("APPROVE（人工）")
        void approveRebuildsProjection() {
            ProductCertificationApplicationEntity pending = application(22L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(pending));
            when(applicationRepository.casTransitionStatus(eq(22L), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.APPROVED.value(), 1L)));
            when(applicationRepository.findById(22L)).thenReturn(Optional.of(pending));

            service.approveForAdmin(22L, 0L, 999L, null, null, "idem-approve");

            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), any());
        }

        @Test
        @DisplayName("APPROVE（系統）：同步快取命中有效 ⇒ 插 SUBMITTED 後在同一交易內核准並重建投影")
        void systemAutoApproveRebuildsProjection() {
            when(govCertificationService.readCachedResult(eq(CERT_A), eq(CertificationType.ORGANIC)))
                    .thenReturn(validResult(CERT_A));
            ProductCertificationApplicationEntity inserted = application(33L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            inserted.setGovVerifyState(ProductCertificationGovVerifyState.VERIFIED.value());
            ProductCertificationApplicationEntity.GovVerifyPayload payload =
                    new ProductCertificationApplicationEntity.GovVerifyPayload();
            payload.setCertNo(CERT_A);
            payload.setHolderName(HOLDER_NAME);
            inserted.setGovVerifyPayload(payload);
            when(sellerGrpcClient.matchCertificateHolder(STORE_ID, HOLDER_NAME))
                    .thenReturn(new SellerGrpcClient.HolderMatch(true, true, "REAL_NAME", true));
            when(applicationRepository.findById(anyLong())).thenReturn(Optional.of(inserted));
            when(applicationRepository.findByIdForUpdate(anyLong())).thenReturn(Optional.of(inserted));
            when(applicationRepository.casTransitionStatus(anyLong(), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of(
                    application(33L, ORGANIC, CERT_A, ProductCertificationStatus.APPROVED.value(), 1L)));

            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), eq(PRODUCT_ID), any(), any(),
                    eq(ORGANIC), eq(CERT_A), any(), eq(false),
                    eq(ProductCertificationGovVerifyState.VERIFIED.value()), any(), any(), any());
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), any());
            assertTrue(capturedEvents().stream().anyMatch(e ->
                            ProductCertificationReviewAction.AUTO_APPROVE.value().equals(e.getAction())
                                    && "SYSTEM".equals(e.getActorRole())),
                    "自動核准也必須寫事件，否則事後查不出這張標章是誰放行的");
        }

        @Test
        @DisplayName("SUPERSEDE（§6.3 Step 4 的併發副產物也要寫事件）")
        void supersedeInStep4WritesEvent() {
            ProductCertificationApplicationEntity otherPending = application(44L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            when(applicationRepository.lockSubmittedByProductAndTypeExceptCertNo(PRODUCT_ID, ORGANIC, CERT_B))
                    .thenReturn(List.of(otherPending));
            when(applicationRepository.transitionToTerminalStatus(eq(List.of(44L)),
                    eq(ProductCertificationStatus.SUBMITTED.value()),
                    eq(ProductCertificationStatus.SUPERSEDED.value()), any())).thenReturn(1);

            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_B))));

            assertTrue(capturedEvents().stream().anyMatch(e ->
                            ProductCertificationReviewAction.SUPERSEDE.value().equals(e.getAction())
                                    && Long.valueOf(44L).equals(e.getApplicationId())),
                    "每一列被 Step 4 SUPERSEDE 都要寫事件（含併發競態造成的退場）");
        }

        @Test
        @DisplayName("WITHDRAW：由 APPROVED 轉出才重建投影；由 SUBMITTED 轉出不動投影")
        void withdrawRebuildsProjectionOnlyFromApproved() {
            ProductCertificationApplicationEntity approved = application(55L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 2L);
            when(productRepository.findByIdIncludingDeleted(PRODUCT_ID))
                    .thenReturn(Optional.of(productWithProjection(ORGANIC, CERT_A)));
            when(applicationRepository.findByIdForUpdate(55L)).thenReturn(Optional.of(approved));
            when(applicationRepository.casTransitionStatus(eq(55L), eq(2L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findById(55L)).thenReturn(Optional.of(approved));

            service.withdrawForSeller(PRODUCT_ID, 55L, STORE_ID, ACCOUNT_ID, 2L, "idem-wd");
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), any());

            org.mockito.Mockito.reset(productRepository);
            when(productRepository.findByIdIncludingDeleted(anyLong()))
                    .thenReturn(Optional.of(productWithProjection(ORGANIC, CERT_A)));
            ProductCertificationApplicationEntity submitted = application(66L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            when(applicationRepository.findByIdForUpdate(66L)).thenReturn(Optional.of(submitted));
            when(applicationRepository.casTransitionStatus(eq(66L), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findById(66L)).thenReturn(Optional.of(submitted));

            service.withdrawForSeller(PRODUCT_ID, 66L, STORE_ID, ACCOUNT_ID, 0L, "idem-wd2");
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }

        @Test
        @DisplayName("REVOKE：標章必須立刻從公開投影消失")
        void revokeRebuildsProjection() {
            ProductCertificationApplicationEntity approved = application(77L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 4L);
            when(productRepository.findByIdIncludingDeleted(PRODUCT_ID))
                    .thenReturn(Optional.of(productWithProjection(ORGANIC, CERT_A)));
            when(applicationRepository.findByIdForUpdate(77L)).thenReturn(Optional.of(approved));
            when(applicationRepository.casTransitionStatus(eq(77L), eq(4L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findById(77L)).thenReturn(Optional.of(approved));
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of());

            service.revokeForAdmin(77L, 4L, 999L, "CERT_HOLDER_MISMATCH", "非本店所有", null, "idem-revoke");

            ArgumentCaptor<List<ProductEntity.CertificationItem>> captor = projectionCaptor();
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), captor.capture());
            assertTrue(captor.getValue().isEmpty(), "撤銷後 approved 集合為空，投影必須跟著清空");
        }

        @Test
        @DisplayName("撤銷缺 reasonCode ⇒ 3028，且不得動到任何列")
        void revokeWithoutReasonCodeIsRejected() {
            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.revokeForAdmin(77L, 4L, 999L, "  ", null, null, "idem-revoke"));
            assertEquals(GrpcResponseCode.CERT_REVIEW_REASON_REQUIRED.code(), e.code());
            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("approved 集合沒變 ⇒ 不覆寫投影、不 bump version")
        void unchangedProjectionIsNotRewritten() {
            ProductEntity product = productWithProjection();
            ProductEntity.CertificationItem item = new ProductEntity.CertificationItem();
            item.setName(String.valueOf(ORGANIC));
            item.setCertNo(CERT_A);
            product.setCertifications(new ArrayList<>(List.of(item)));
            when(productRepository.findByIdIncludingDeleted(PRODUCT_ID)).thenReturn(Optional.of(product));
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of(
                    application(11L, ORGANIC, CERT_A, ProductCertificationStatus.APPROVED.value(), 1L)));

            assertFalse(service.rebuildProjection(PRODUCT_ID));
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }
    }

    @Nested
    @DisplayName("§6.2 非法輸入：剔除該筆，不拋例外、不回 4xx")
    class InvalidInput {
        @Test
        @DisplayName("非法 type 與非法 certNo 各自被剔除，其他合法筆數照常進申請表")
        void illegalEntriesAreDroppedWithoutThrowing() {
            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(syncCommand(true, List.of(
                    input("產銷履歷", CERT_A),
                    input(ORGANIC, "abc def"),
                    input(ORGANIC, CERT_B))));

            assertEquals(2, warnings.size());
            assertEquals(CertificationWarningDTO.REASON_INVALID_TYPE, warnings.get(0).reason());
            assertEquals("產銷履歷", warnings.get(0).certificationType(),
                    "警告要原樣回送賣家送來的值，前端不得假設它是合法碼");
            assertEquals(CertificationWarningDTO.REASON_INVALID_CERT_NO, warnings.get(1).reason());

            verify(applicationRepository, times(1)).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
            verify(applicationRepository).insertSubmittedIfAbsent(any(), eq(PRODUCT_ID), any(), any(),
                    eq(ORGANIC), eq(CERT_B), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("ON CONFLICT DO NOTHING 沒插進去 ⇒ 落進 certificationWarnings，不 rollback、不回 4xx")
        void concurrentConflictBecomesWarningNotError() {
            when(applicationRepository.insertSubmittedIfAbsent(any(), any(), any(), any(), any(), any(),
                    any(), anyBooleanArg(), any(), any(), any(), any())).thenReturn(0);

            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(
                    syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            assertEquals(1, warnings.size());
            assertEquals(CertificationWarningDTO.REASON_CONCURRENT_CONFLICT, warnings.get(0).reason());
        }

        @Test
        @DisplayName("同一次請求送兩筆完全相同的 (type, certNo) ⇒ 只建一筆，也不發警告")
        void duplicateInputIsDeduped() {
            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(syncCommand(true, List.of(
                    input(ORGANIC, CERT_A), input(ORGANIC, CERT_A))));

            assertTrue(warnings.isEmpty());
            verify(applicationRepository, times(1)).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
        }
    }

    @Nested
    @DisplayName("§6.2.9：certNo 的合法性依類型而異")
    class CertNoRuleByType {
        @Test
        @DisplayName("同一個 ISO 22000:2018：3705 保留、3701 剔除")
        void sameValueOppositeOutcomeAcrossTypes() {
            String isoNo = "ISO 22000:2018";

            List<CertificationWarningDTO> relaxed = service.syncFromProductWrite(
                    syncCommand(true, List.of(input(3705, isoNo))));
            assertTrue(relaxed.isEmpty(), "3705 僅人工審核，含冒號與空格的真實編號必須保留");
            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3705), eq(isoNo), any(), anyBooleanArg(), any(), any(), any(), any());

            org.mockito.Mockito.reset(applicationRepository);
            stubEmptyRepository();

            List<CertificationWarningDTO> strict = service.syncFromProductWrite(
                    syncCommand(true, List.of(input(3701, isoNo))));
            assertEquals(1, strict.size());
            assertEquals(CertificationWarningDTO.REASON_INVALID_CERT_NO, strict.get(0).reason(),
                    "3701 的值會被組進政府 API 查詢字串，必須維持嚴格白名單");
            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("HACCP／GMP 的空格與斜線編號必須保留（放寬類不是不驗，是換一組規則）")
        void relaxedTypesAcceptRealWorldFormats() {
            service.syncFromProductWrite(syncCommand(true, List.of(
                    input(3704, "HACCP 2026 DP 0047"),
                    input(3706, "GMP/2026/0031"))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3704), eq("HACCP 2026 DP 0047"), any(), anyBooleanArg(), any(), any(), any(), any());
            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3706), eq("GMP/2026/0031"), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("放寬類仍擋控制字元與角括號")
        void relaxedTypesStillRejectControlCharsAndAngleBrackets() {
            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(syncCommand(true, List.of(
                    input(3704, "HACCP2026"),
                    input(3705, "<script>ISO</script>"))));

            assertEquals(2, warnings.size());
            assertTrue(warnings.stream().allMatch(w ->
                    CertificationWarningDTO.REASON_INVALID_CERT_NO.equals(w.reason())));
            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("長度用字元數不是位元組：64 個中文字通過、65 個被擋")
        void relaxedLengthIsCountedInCharactersNotBytes() {
            String sixtyFour = "食".repeat(64);
            String sixtyFive = "食".repeat(65);

            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(syncCommand(true, List.of(
                    input(3706, sixtyFour))));
            assertTrue(warnings.isEmpty(), "64 個中文字 = 192 bytes，用 byte 長度判會被誤擋");
            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3706), eq(sixtyFour), any(), anyBooleanArg(), any(), any(), any(), any());

            org.mockito.Mockito.reset(applicationRepository);
            stubEmptyRepository();

            warnings = service.syncFromProductWrite(syncCommand(true, List.of(input(3706, sixtyFive))));
            assertEquals(1, warnings.size());
            assertEquals(CertificationWarningDTO.REASON_INVALID_CERT_NO, warnings.get(0).reason());
        }

        @Test
        @DisplayName("放寬類：存進 DB 的必須是正規化（trim）後的值，不是原值")
        void relaxedTypesPersistNormalizedValue() {
            service.syncFromProductWrite(syncCommand(true, List.of(
                    input(3704, "  HACCP-2026-DP-0047\n"))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3704), eq("HACCP-2026-DP-0047"), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("嚴格類對原值判：前後空白直接判不合法，不先 trim 再放行")
        void strictTypesJudgeRawValueWithoutTrimming() {
            List<CertificationWarningDTO> warnings = service.syncFromProductWrite(syncCommand(true, List.of(
                    input(ORGANIC, " " + CERT_A + " "))));

            assertEquals(1, warnings.size());
            assertEquals(CertificationWarningDTO.REASON_INVALID_CERT_NO, warnings.get(0).reason());
            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("單筆 submit：非法 certNo 回業務碼，不走剔除")
        void singleSubmitReturnsBusinessCodeInsteadOfDropping() {
            when(productRepository.findByIdAndStoreId(PRODUCT_ID, STORE_ID))
                    .thenReturn(Optional.of(productWithProjection()));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.submitForSeller(PRODUCT_ID, STORE_ID, ACCOUNT_ID, "3701", "ISO 22000:2018", "idem-submit"));
            assertEquals(GrpcResponseCode.INVALID_PARAM.code(), e.code());
            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("單筆 submit：放寬類的合法編號要能送出，且存正規化後的值")
        void singleSubmitAcceptsRelaxedTypeAndPersistsNormalized() {
            when(productRepository.findByIdAndStoreId(PRODUCT_ID, STORE_ID))
                    .thenReturn(Optional.of(productWithProjection()));
            ProductCertificationApplicationEntity created = application(91L, 3705, "ISO 22000:2018",
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            when(applicationRepository.findById(anyLong())).thenReturn(Optional.of(created));
            when(applicationRepository.findByIdForUpdate(anyLong())).thenReturn(Optional.of(created));

            service.submitForSeller(PRODUCT_ID, STORE_ID, ACCOUNT_ID, "3705", "  ISO 22000:2018  ", "idem-submit");

            verify(applicationRepository).insertSubmittedIfAbsent(any(), eq(PRODUCT_ID), any(), any(),
                    eq(3705), eq("ISO 22000:2018"), any(), anyBooleanArg(),
                    eq(ProductCertificationGovVerifyState.UNSUPPORTED.value()), any(), any(), any());
        }
    }

    @Nested
    @DisplayName("§6.3 Step 1–3：冪等與裁決不可被重送繞過")
    class IdempotencyAndManualReview {
        @Test
        @DisplayName("Step 1：同組已 APPROVED ⇒ no-op，不再建申請、也不執行 Step 4")
        void alreadyApprovedIsNoop() {
            when(applicationRepository.findByProductTypeCertNoAndStatuses(PRODUCT_ID, ORGANIC, CERT_A,
                    List.of(ProductCertificationStatus.APPROVED.value())))
                    .thenReturn(List.of(application(11L, ORGANIC, CERT_A,
                            ProductCertificationStatus.APPROVED.value(), 1L)));

            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            verify(applicationRepository, never()).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    any(), any(), any(), anyBooleanArg(), any(), any(), any(), any());
            verify(applicationRepository, never())
                    .lockSubmittedByProductAndTypeExceptCertNo(anyLong(), anyInt(), anyString());
        }

        @Test
        @DisplayName("Step 3：曾被 REJECTED 的號碼重送 ⇒ requiresManualReview=true（永不自動核准）")
        void resubmittingRejectedNumberRequiresManualReview() {
            when(applicationRepository.findByProductTypeCertNoAndStatuses(PRODUCT_ID, ORGANIC, CERT_A,
                    List.of(ProductCertificationStatus.REJECTED.value(),
                            ProductCertificationStatus.REVOKED.value())))
                    .thenReturn(List.of(application(11L, ORGANIC, CERT_A,
                            ProductCertificationStatus.REJECTED.value(), 2L)));
            when(govCertificationService.readCachedResult(eq(CERT_A), any())).thenReturn(validResult(CERT_A));
            ProductCertificationApplicationEntity inserted = application(33L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            inserted.setGovVerifyState(ProductCertificationGovVerifyState.VERIFIED.value());
            inserted.setRequiresManualReview(true);
            when(applicationRepository.findById(anyLong())).thenReturn(Optional.of(inserted));
            when(applicationRepository.findByIdForUpdate(anyLong())).thenReturn(Optional.of(inserted));

            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(ORGANIC), eq(CERT_A), any(), eq(true), any(), any(), any(), any());
            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("3703 CAS 即使查驗通過也不得自動核准")
        void casTypeIsNeverAutoApproved() {
            int cas = 3703;
            when(govCertificationService.readCachedResult(eq("010105"), eq(CertificationType.CAS)))
                    .thenReturn(new GovCertificationService.GovVerifyResult(
                            "3703", "010105", "2026-08-26T04:12:09Z", true,
                            GovCertificationService.Validity.VALID, null, null,
                            "○○食品股份有限公司", "台南市", null, "冷凍蔬菜", 173, null));
            ProductCertificationApplicationEntity inserted = application(88L, cas, "010105",
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            inserted.setGovVerifyState(ProductCertificationGovVerifyState.VERIFIED.value());
            when(applicationRepository.findById(anyLong())).thenReturn(Optional.of(inserted));
            when(applicationRepository.findByIdForUpdate(anyLong())).thenReturn(Optional.of(inserted));

            service.syncFromProductWrite(syncCommand(true, List.of(input(cas, "010105"))));

            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }

        @Test
        @DisplayName("3704 HACCP ⇒ UNSUPPORTED，且不讀查驗快取")
        void unsupportedTypeSkipsVerification() {
            service.syncFromProductWrite(syncCommand(true, List.of(input(3704, "HACCP-2026-DP-0047"))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(3704), eq("HACCP-2026-DP-0047"), any(), anyBooleanArg(),
                    eq(ProductCertificationGovVerifyState.UNSUPPORTED.value()), any(), any(), any());
            verify(govCertificationService, never()).readCachedResult(anyString(), any());
        }

        @Test
        @DisplayName("同步階段只讀快取，絕不呼叫政府 API")
        void syncPathNeverCallsGovApi() {
            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            verify(govCertificationService, never()).verify(anyString(), any());
            verify(govCertificationService, never()).verifyDetailed(anyString(), any());
            verify(govCertificationService, never()).verifyDetailedForBackground(anyString(), any());
        }
    }

    @Nested
    @DisplayName("§8.5.1 持有人歸屬比對（自動核准的第五個條件）")
    class HolderAttribution {
        private ProductCertificationApplicationEntity arrangeEligible(String holderName) {
            ProductCertificationApplicationEntity app = application(HOLDER_APP_ID, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            app.setRequiresManualReview(false);
            app.setGovVerifyState(ProductCertificationGovVerifyState.VERIFIED.value());
            ProductCertificationApplicationEntity.GovVerifyPayload payload =
                    new ProductCertificationApplicationEntity.GovVerifyPayload();
            payload.setCertType(String.valueOf(ORGANIC));
            payload.setCertNo(CERT_A);
            payload.setValidity("VALID");
            payload.setHolderName(holderName);
            app.setGovVerifyPayload(payload);

            when(applicationRepository.findByIdForUpdate(HOLDER_APP_ID)).thenReturn(Optional.of(app));
            when(applicationRepository.casTransitionStatus(eq(HOLDER_APP_ID), eq(0L), anyString(),
                    anyString(), any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findApprovedByProductId(PRODUCT_ID)).thenReturn(List.of(
                    application(HOLDER_APP_ID, ORGANIC, CERT_A,
                            ProductCertificationStatus.APPROVED.value(), 1L)));
            when(applicationRepository.markRequiresManualReview(HOLDER_APP_ID)).thenReturn(1);
            return app;
        }

        private void assertParkedForManualReview(boolean approved) {
            assertFalse(approved, "業者名稱歸屬未通過時不得自動核准");
            verify(applicationRepository).markRequiresManualReview(HOLDER_APP_ID);
            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
            verify(productRepository, never()).updateCertificationProjection(anyLong(), any());
        }

        @Test
        @DisplayName("業者名稱屬於本賣家 ⇒ 照常自動核准（新條件不得誤傷正常賣家）")
        void matchedHolderIsAutoApproved() {
            arrangeEligible(HOLDER_NAME);
            when(sellerGrpcClient.matchCertificateHolder(STORE_ID, HOLDER_NAME))
                    .thenReturn(new SellerGrpcClient.HolderMatch(true, true, "REAL_NAME", true));

            assertTrue(service.approveBySystem(HOLDER_APP_ID), "五個條件全部成立就該核准");

            verify(applicationRepository).casTransitionStatus(eq(HOLDER_APP_ID), eq(0L),
                    eq(ProductCertificationStatus.SUBMITTED.value()),
                    eq(ProductCertificationStatus.APPROVED.value()),
                    any(), any(), any(), any(), any());
            verify(applicationRepository, never()).markRequiresManualReview(anyLong());
            verify(productRepository).updateCertificationProjection(eq(PRODUCT_ID), any());
            assertTrue(capturedEvents().stream().anyMatch(e ->
                            ProductCertificationReviewAction.AUTO_APPROVE.value().equals(e.getAction())),
                    "自動核准仍須寫 AUTO_APPROVE 事件");
        }

        @Test
        @DisplayName("HOLDER_MISMATCH：賣家有已通過的名稱但對不上 ⇒ 不核准並轉人工")
        void mismatchedHolderIsParkedForManualReview() {
            arrangeEligible(HOLDER_NAME);
            when(sellerGrpcClient.matchCertificateHolder(STORE_ID, HOLDER_NAME))
                    .thenReturn(new SellerGrpcClient.HolderMatch(false, true, "NONE", true));

            assertParkedForManualReview(service.approveBySystem(HOLDER_APP_ID));
        }

        @Test
        @DisplayName("SELLER_HAS_NO_VERIFIED_NAME：賣家無已通過 KYC ⇒ 不核准並轉人工")
        void sellerWithoutVerifiedNameIsParkedForManualReview() {
            arrangeEligible(HOLDER_NAME);
            when(sellerGrpcClient.matchCertificateHolder(STORE_ID, HOLDER_NAME))
                    .thenReturn(new SellerGrpcClient.HolderMatch(false, false, "NONE", true));

            assertParkedForManualReview(service.approveBySystem(HOLDER_APP_ID));
        }

        @Test
        @DisplayName("LOOKUP_UNAVAILABLE：比對 RPC 失敗 ⇒ fail-closed，不核准並轉人工")
        void lookupFailureFailsClosed() {
            arrangeEligible(HOLDER_NAME);
            when(sellerGrpcClient.matchCertificateHolder(STORE_ID, HOLDER_NAME))
                    .thenReturn(SellerGrpcClient.HolderMatch.unavailable());

            assertParkedForManualReview(service.approveBySystem(HOLDER_APP_ID));
        }

        @Test
        @DisplayName("NO_HOLDER_NAME（null）：不核准並轉人工，且完全不呼叫 seller-service")
        void nullHolderNameSkipsRpcAndParks() {
            arrangeEligible(null);

            assertParkedForManualReview(service.approveBySystem(HOLDER_APP_ID));
            verify(sellerGrpcClient, never()).matchCertificateHolder(anyLong(), any());
        }

        @Test
        @DisplayName("NO_HOLDER_NAME（空字串）：不核准並轉人工，且完全不呼叫 seller-service")
        void blankHolderNameSkipsRpcAndParks() {
            arrangeEligible("   ");

            assertParkedForManualReview(service.approveBySystem(HOLDER_APP_ID));
            verify(sellerGrpcClient, never()).matchCertificateHolder(anyLong(), any());
        }

        static Stream<Arguments> blockingReasons() {
            return Stream.of(
                    Arguments.of("HOLDER_MISMATCH", HOLDER_NAME,
                            new SellerGrpcClient.HolderMatch(false, true, "NONE", true)),
                    Arguments.of("SELLER_HAS_NO_VERIFIED_NAME", HOLDER_NAME,
                            new SellerGrpcClient.HolderMatch(false, false, "NONE", true)),
                    Arguments.of("LOOKUP_UNAVAILABLE", HOLDER_NAME,
                            SellerGrpcClient.HolderMatch.unavailable()),
                    Arguments.of("NO_HOLDER_NAME", null, null));
        }

        @ParameterizedTest(name = "{0}")
        @MethodSource("blockingReasons")
        @DisplayName("四種不放行的成因，沒有一種可以導向 REJECTED")
        void neverRejectsForAnyReason(String reason, String holderName,
                                      SellerGrpcClient.HolderMatch match) {
            ProductCertificationApplicationEntity app = arrangeEligible(holderName);
            if (match != null) {
                when(sellerGrpcClient.matchCertificateHolder(STORE_ID, holderName)).thenReturn(match);
            }

            assertFalse(service.approveBySystem(HOLDER_APP_ID), reason + " 不得自動核准");

            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
            verify(applicationRepository, never()).transitionToTerminalStatus(any(), anyString(),
                    anyString(), any());
            verify(reviewEventRepository, never()).insert(any());
            assertEquals(ProductCertificationStatus.SUBMITTED.value(), app.getStatus(),
                    reason + " 必須維持 SUBMITTED；改成 REJECTED 就退回設計書要取代的舊行為（§0.2）");
        }
    }

    @Nested
    @DisplayName("§9.1 賣家專用端點")
    class SellerEndpoints {
        @Test
        @DisplayName("非本人商品一律當成不存在（防 IDOR 枚舉）")
        void foreignProductLooksMissing() {
            when(productRepository.findByIdAndStoreId(PRODUCT_ID, STORE_ID)).thenReturn(Optional.empty());

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.submitForSeller(PRODUCT_ID, STORE_ID, ACCOUNT_ID, "3701", CERT_A, "idem-submit"));
            assertEquals(GrpcResponseCode.PRODUCT_NOT_FOUND.code(), e.code());
        }

        @Test
        @DisplayName("專用端點的併發衝突回 typed 409（3029），不是靜默跳過")
        void dedicatedEndpointReturnsTypedConflict() {
            when(productRepository.findByIdAndStoreId(PRODUCT_ID, STORE_ID))
                    .thenReturn(Optional.of(productWithProjection()));
            when(applicationRepository.insertSubmittedIfAbsent(any(), any(), any(), any(), any(), any(),
                    any(), anyBooleanArg(), any(), any(), any(), any())).thenReturn(0);

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.submitForSeller(PRODUCT_ID, STORE_ID, ACCOUNT_ID, "3701", CERT_A, "idem-submit"));
            assertEquals(GrpcResponseCode.CERT_APPLICATION_DUPLICATE_PENDING.code(), e.code());
        }

        @Test
        @DisplayName("撤回別人的申請 ⇒ 當成不存在（3025），不得洩漏它存在")
        void withdrawingForeignApplicationLooksMissing() {
            ProductCertificationApplicationEntity other = application(55L, ORGANIC, CERT_A,
                    ProductCertificationStatus.APPROVED.value(), 1L);
            other.setStoreId(999999L);
            when(applicationRepository.findByIdForUpdate(55L)).thenReturn(Optional.of(other));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.withdrawForSeller(PRODUCT_ID, 55L, STORE_ID, ACCOUNT_ID, 1L, "idem-wd"));
            assertEquals(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND.code(), e.code());
        }
    }

    @Nested
    @DisplayName("§9.3 ADM 重新查驗：只查驗、不改 status")
    class Reverify {
        @Test
        @DisplayName("查驗通過也不自動核准，只回寫查驗欄位")
        void reverifyNeverChangesStatus() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(eq(99L), eq(1L), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(applicationRepository).casUpdateGovVerifyResult(eq(99L), eq(1L),
                    eq(ProductCertificationGovVerifyState.VERIFIED.value()), any(), any());
            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("政府 API 不可用 ⇒ 落 UNAVAILABLE，絕不得落成 NOT_FOUND")
        void govUnavailableNeverBecomesNotFound() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenThrow(new GovCertificationService.GovApiUnavailableException("API_ID&API_KEY不符"));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(applicationRepository).casUpdateGovVerifyResult(eq(99L), eq(1L),
                    eq(ProductCertificationGovVerifyState.UNAVAILABLE.value()), any(), any());
        }

        @Test
        @DisplayName("3704 等不支援線上驗證的類型 ⇒ 落 UNSUPPORTED，不打外部 API")
        void unsupportedTypeSkipsExternalCall() {
            ProductCertificationApplicationEntity app = application(99L, 3704, "HACCP-2026-DP-0047",
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService, never()).verifyDetailedForBackground(anyString(), any());
            verify(govCertificationService, never()).verifyDetailedForceRefresh(anyString(), any());
            verify(applicationRepository).casUpdateGovVerifyResult(eq(99L), eq(1L),
                    eq(ProductCertificationGovVerifyState.UNSUPPORTED.value()), any(), any());
        }

        @Test
        @DisplayName("🔴 reverify 走繞過結果快取的路徑，不得走會讀快取的背景路徑")
        void reverifyBypassesResultCache() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService).verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC);
            verify(govCertificationService, never()).verifyDetailedForBackground(anyString(), any());
        }

        @Test
        @DisplayName("反向：MQ 背景查驗仍走讀快取的路徑（配額只花在 ADM 手動觸發上）")
        void backgroundVerifyStillUsesCache() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForBackground(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.runBackgroundVerify(99L);

            verify(govCertificationService).verifyDetailedForBackground(CERT_A, CertificationType.ORGANIC);
            verify(govCertificationService, never()).verifyDetailedForceRefresh(anyString(), any());
        }

        @Test
        @DisplayName("🔴 冷卻窗內重複觸發 ⇒ 回 3030，且完全不打政府 API")
        void cooldownBlocksRepeatedReverify() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc().minusSeconds(10));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.reverifyForAdmin(99L, 999L, "idem-reverify"));

            assertEquals(GrpcResponseCode.CERT_REVERIFY_COOLDOWN.code(), e.code());
            verify(govCertificationService, never()).verifyDetailedForceRefresh(anyString(), any());
            verify(govCertificationService, never()).verifyDetailedForBackground(anyString(), any());
            verify(applicationRepository, never())
                    .casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any());
        }

        @Test
        @DisplayName("被擋時訊息講得出「幾秒前查的」與「還要等多久」")
        void cooldownMessageTellsAdminWhy() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc().minusSeconds(10));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.reverifyForAdmin(99L, 999L, "idem-reverify"));

            assertTrue(e.getMessage().contains("10 秒前"), "實際=" + e.getMessage());
            assertTrue(e.getMessage().contains("50 秒後"), "實際=" + e.getMessage());
            assertTrue(e.getMessage().contains("配額"),
                    "要講出為什麼有這個限制，否則管理員只會覺得系統壞了：" + e.getMessage());
        }

        @Test
        @DisplayName("剛查完就再按（elapsed=0）⇒ 訊息說「剛剛」，不說「0 秒前」")
        void cooldownMessageReadsNaturallyAtZeroElapsed() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc());
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.reverifyForAdmin(99L, 999L, "idem-reverify-zero"));

            assertTrue(e.getMessage().contains("剛剛查驗過"), "實際=" + e.getMessage());
            assertFalse(e.getMessage().contains("0 秒前"),
                    "「0 秒前」是壞掉的字串感，不該出現：" + e.getMessage());
            assertTrue(e.getMessage().contains("60 秒後"), "還要等多久仍要講出來：" + e.getMessage());
        }

        @Test
        @DisplayName("🔴 gov_verified_at 為 NULL（legacy 列首次查驗）不套用冷卻")
        void cooldownDoesNotBlockLegacyFirstVerify() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(null);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService).verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC);
        }

        @Test
        @DisplayName("冷卻窗過了就放行（不是永久鎖住）")
        void cooldownExpiresAndAllowsAgain() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc().minusSeconds(
                    ProductCertificationApplicationService.REVERIFY_COOLDOWN_SECONDS + 1));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService).verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC);
        }

        @Test
        @DisplayName("🔴 租約被別人持有（另一個查驗還在飛）⇒ 擋下，且不打政府 API")
        void leaseHeldByConcurrentAdminBlocks() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc().minusDays(3));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(redisValueOps.setIfAbsent(anyString(), anyString(), anyLong(), any())).thenReturn(false);

            ProductBusinessException e = assertThrows(ProductBusinessException.class,
                    () -> service.reverifyForAdmin(99L, 999L, "idem-reverify"));

            assertEquals(GrpcResponseCode.CERT_REVERIFY_COOLDOWN.code(), e.code());
            assertTrue(e.getMessage().contains("正在進行中"), "實際=" + e.getMessage());
            verify(govCertificationService, never()).verifyDetailedForceRefresh(anyString(), any());
        }

        @Test
        @DisplayName("查驗結束會釋放租約；即使查驗拋例外也要還")
        void leaseIsAlwaysReleased() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(null);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");
            verify(redisTemplate).delete("cert:reverify:lease:99");

            org.mockito.Mockito.clearInvocations(redisTemplate);
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenThrow(new IllegalStateException("boom"));
            assertThrows(IllegalStateException.class,
                    () -> service.reverifyForAdmin(99L, 999L, "idem-reverify-2"));
            verify(redisTemplate).delete("cert:reverify:lease:99");
        }

        @Test
        @DisplayName("Redis 失聯 ⇒ 租約 fail-open，功能不中斷")
        void redisOutageFailsOpen() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(null);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(redisValueOps.setIfAbsent(anyString(), anyString(), anyLong(), any()))
                    .thenThrow(new org.springframework.dao.QueryTimeoutException("redis down"));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService).verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC);
        }

        @Test
        @DisplayName("反向：MQ 背景查驗不套用冷卻（它讀快取，本來就不燒配額）")
        void backgroundVerifyNotSubjectToCooldown() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            app.setGovVerifiedAt(DateTimeUtils.nowUtc().minusSeconds(1));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForBackground(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(validResult(CERT_A));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.runBackgroundVerify(99L);

            verify(govCertificationService).verifyDetailedForBackground(CERT_A, CertificationType.ORGANIC);
        }

        @Test
        @DisplayName("回寫的 gov_verified_at 來自這一次查詢的 queriedAt，不是舊快取的時間")
        void reverifyWritesFreshVerifiedAt() {
            ProductCertificationApplicationEntity app = application(99L, ORGANIC, CERT_A,
                    ProductCertificationStatus.SUBMITTED.value(), 1L);
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(app));
            when(govCertificationService.verifyDetailedForceRefresh(CERT_A, CertificationType.ORGANIC))
                    .thenReturn(new GovCertificationService.GovVerifyResult(
                            "3701", CERT_A, "2026-08-27T09:30:00Z", true,
                            GovCertificationService.Validity.VALID, "通過", "2028-10-14",
                            "○○農場", "台南市", "○○驗證公司", "小松菜", 1, null));
            when(applicationRepository.casUpdateGovVerifyResult(anyLong(), anyLong(), anyString(), any(), any()))
                    .thenReturn(1);

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            ArgumentCaptor<java.time.LocalDateTime> verifiedAt =
                    ArgumentCaptor.forClass(java.time.LocalDateTime.class);
            verify(applicationRepository).casUpdateGovVerifyResult(eq(99L), eq(1L),
                    eq(ProductCertificationGovVerifyState.VERIFIED.value()), any(), verifiedAt.capture());
            assertEquals(java.time.LocalDateTime.of(2026, 8, 27, 9, 30, 0), verifiedAt.getValue());
        }
    }

    @Nested
    @DisplayName("§4.1 source 與 submitted_by_account_id")
    class WriteSourceAndSubmitter {
        @Test
        @DisplayName("代行寫入 ⇒ source = DELEGATED_ADMIN，稽核 actor_role = ADMIN")
        void delegatedWriteIsRecordedAsDelegatedAdmin() {
            service.syncFromProductWrite(
                    new ProductCertificationApplicationService.CertificationSyncCommand(
                            PRODUCT_ID, STORE_ID, null,
                            ProductCertificationSource.DELEGATED_ADMIN.value(), true,
                            List.of(input(ORGANIC, CERT_A))));

            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(), any(),
                    eq(ORGANIC), eq(CERT_A),
                    eq(ProductCertificationSource.DELEGATED_ADMIN.value()),
                    anyBooleanArg(), any(), any(), any(), any());
            assertEquals("ADMIN", capturedEvents().get(0).getActorRole());
        }

        @Test
        @DisplayName("submitted_by_account_id 絕不可被 storeId 頂替")
        void submitterIsNeverSubstitutedByStoreId() {
            service.syncFromProductWrite(syncCommand(true, List.of(input(ORGANIC, CERT_A))));

            ArgumentCaptor<Long> submitter = ArgumentCaptor.forClass(Long.class);
            verify(applicationRepository).insertSubmittedIfAbsent(any(), any(), any(),
                    submitter.capture(), any(), any(), any(), anyBooleanArg(),
                    any(), any(), any(), any());
            assertFalse(STORE_ID.equals(submitter.getValue()),
                    "storeId 是營運鍵，不是登入 principal —— 頂替只有 re-key 過的店家會錯且無告警");
        }
    }

    @Nested
    @DisplayName("§16.3 冪等：idempotencyKey 必須真的被消費")
    class Idempotency {
        @Test
        @DisplayName("reverify 重放 ⇒ 不再打政府 API")
        void reverifyReplayDoesNotCallGovApiAgain() {
            when(idempotencyService.acquireLock(eq("idem-reverify"), any(), anyString(), any(), any()))
                    .thenReturn(Optional.of(new CertificationApplicationRefDTO("99")));
            when(applicationRepository.findById(99L)).thenReturn(Optional.of(
                    application(99L, ORGANIC, CERT_A, ProductCertificationStatus.SUBMITTED.value(), 1L)));

            service.reverifyForAdmin(99L, 999L, "idem-reverify");

            verify(govCertificationService, never()).verifyDetailedForBackground(anyString(), any());
            verify(applicationRepository, never()).casUpdateGovVerifyResult(anyLong(), anyLong(),
                    anyString(), any(), any());
        }

        @Test
        @DisplayName("核准重放 ⇒ 重讀當前狀態，且不重複執行狀態轉移")
        void approveReplayRereadsCurrentStateAndDoesNotRerun() {
            when(idempotencyService.acquireLock(eq("idem-approve"), any(), anyString(), any(), any()))
                    .thenReturn(Optional.of(new CertificationApplicationRefDTO("22")));
            when(applicationRepository.findById(22L)).thenReturn(Optional.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.SUPERSEDED.value(), 4L)));

            ProductCertificationApplicationEntity replayed =
                    service.approveForAdmin(22L, 0L, 999L, null, null, "idem-approve");

            assertEquals(ProductCertificationStatus.SUPERSEDED.value(), replayed.getStatus(),
                    "重放必須回當前狀態；回快照會讓呼叫端以為它還是 APPROVED");
            verify(applicationRepository, never()).findByIdForUpdate(anyLong());
            verify(applicationRepository, never()).casTransitionStatus(anyLong(), anyLong(), anyString(),
                    anyString(), any(), any(), any(), any(), any());
        }

        @Test
        @DisplayName("成功後要標記冪等成功，存的是申請 ID 不是整份快照")
        void successMarksIdempotencyWithApplicationId() {
            ProductCertificationApplicationEntity pending = application(22L, ORGANIC, CERT_B,
                    ProductCertificationStatus.SUBMITTED.value(), 0L);
            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(pending));
            when(applicationRepository.casTransitionStatus(eq(22L), eq(0L), anyString(), anyString(),
                    any(), any(), any(), any(), any())).thenReturn(1);
            when(applicationRepository.findById(22L)).thenReturn(Optional.of(pending));

            service.approveForAdmin(22L, 0L, 999L, null, null, "idem-approve");

            verify(idempotencyService).markSucceeded(eq("idem-approve"), eq(999L),
                    eq(new CertificationApplicationRefDTO("22")));
        }

        @Test
        @DisplayName("失敗要標記冪等失敗（否則同一把 key 永遠卡在 IN_PROGRESS）")
        void failureMarksIdempotencyFailed() {
            when(applicationRepository.findByIdForUpdate(22L)).thenReturn(Optional.of(
                    application(22L, ORGANIC, CERT_B, ProductCertificationStatus.SUBMITTED.value(), 5L)));

            assertThrows(ProductBusinessException.class,
                    () -> service.approveForAdmin(22L, 2L, 999L, null, null, "idem-approve"));

            verify(idempotencyService).markFailed("idem-approve", 999L);
        }
    }

    private ProductCertificationApplicationService.CertificationSyncCommand syncCommand(
            boolean updateCertifications,
            List<ProductCertificationApplicationService.CertificationInput> certs) {
        return new ProductCertificationApplicationService.CertificationSyncCommand(
                PRODUCT_ID, STORE_ID, null,
                ProductCertificationSource.SELLER.value(), updateCertifications, certs);
    }

    private static ProductCertificationApplicationService.CertificationInput input(int type, String certNo) {
        return new ProductCertificationApplicationService.CertificationInput(String.valueOf(type), certNo);
    }

    private static ProductCertificationApplicationService.CertificationInput input(String type, String certNo) {
        return new ProductCertificationApplicationService.CertificationInput(type, certNo);
    }

    private static ProductCertificationApplicationEntity application(Long id, int type, String certNo,
                                                                      String status, Long version) {
        ProductCertificationApplicationEntity entity = new ProductCertificationApplicationEntity();
        entity.setId(id);
        entity.setProductId(PRODUCT_ID);
        entity.setStoreId(STORE_ID);
        entity.setSubmittedByAccountId(ACCOUNT_ID);
        entity.setCertificationType(type);
        entity.setCertificateNo(certNo);
        entity.setStatus(status);
        entity.setSource(ProductCertificationSource.SELLER.value());
        entity.setRequiresManualReview(false);
        entity.setGovVerifyState(ProductCertificationGovVerifyState.PENDING.value());
        entity.setVersion(version);
        entity.setSubmittedAt(LocalDateTime.now());
        return entity;
    }

    private static ProductEntity productWithProjection() {
        ProductEntity product = new ProductEntity();
        product.setId(PRODUCT_ID);
        product.setStoreId(STORE_ID);
        product.setVersion(1L);
        product.setCertifications(new ArrayList<>());
        return product;
    }

    private static ProductEntity productWithProjection(int type, String certNo) {
        ProductEntity product = productWithProjection();
        ProductEntity.CertificationItem item = new ProductEntity.CertificationItem();
        item.setName(String.valueOf(type));
        item.setCertNo(certNo);
        product.setCertifications(new ArrayList<>(List.of(item)));
        return product;
    }

    private static GovCertificationService.GovVerifyResult validResult(String certNo) {
        return new GovCertificationService.GovVerifyResult(
                "3701", certNo, "2026-08-26T04:12:07Z", true,
                GovCertificationService.Validity.VALID, "通過", "2028-10-14",
                "○○農場", "台南市", "○○驗證公司", "小松菜", 1, null);
    }

    private List<ProductCertificationReviewEventEntity> capturedEvents() {
        ArgumentCaptor<ProductCertificationReviewEventEntity> captor =
                ArgumentCaptor.forClass(ProductCertificationReviewEventEntity.class);
        verify(reviewEventRepository, org.mockito.Mockito.atLeastOnce()).insert(captor.capture());
        List<ProductCertificationReviewEventEntity> events = captor.getAllValues();
        assertNotNull(events);
        return events;
    }

    @SuppressWarnings("unchecked")
    private static ArgumentCaptor<List<ProductEntity.CertificationItem>> projectionCaptor() {
        return ArgumentCaptor.forClass((Class<List<ProductEntity.CertificationItem>>) (Class<?>) List.class);
    }

}
