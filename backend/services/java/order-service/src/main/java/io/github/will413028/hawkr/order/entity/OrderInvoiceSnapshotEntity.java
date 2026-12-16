package io.github.will413028.hawkr.order.entity;

import com.baomidou.mybatisplus.annotation.FieldFill;
import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.time.LocalDateTime;

@Data
@TableName("order_invoice_snapshots")
public class OrderInvoiceSnapshotEntity {
    @TableId(type = IdType.INPUT)
    private Long id;

    private String orderNo;

    private Integer snapshotVersion;

    private String invoiceKind;

    private String carrierSelectionMode;

    private Long buyerInvoicePreferenceId;

    private String buyerTaxId;

    private String buyerTitle;

    private String donationCode;

    private String notifyEmail;

    private String revisionIdempotencyKey;

    @TableField(fill = FieldFill.INSERT)
    private LocalDateTime createdAt;
}
