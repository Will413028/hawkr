#!/bin/bash

set -euo pipefail

export LC_ALL=C

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
MD_DIR="$(dirname "$SCRIPT_DIR")"
PROJECT_ROOT="$(cd "$MD_DIR/../.." && pwd)"

GO_OUTPUT_DIR="$PROJECT_ROOT/internal/platform/codemeta"
GO_ERRORS_OUTPUT_FILE="$PROJECT_ROOT/pkg/errors/bizcode/bizcode.go"
GO_MEDIA_OUTPUT_FILE="$PROJECT_ROOT/pkg/media/ref_type.go"
GO_LABELS_OUTPUT_FILE="$PROJECT_ROOT/pkg/codemeta/labels.go"
GO_REGISTRY_OUTPUT_FILE="$PROJECT_ROOT/pkg/codemeta/registry.go"
MONOREPO_ROOT="$(cd "$PROJECT_ROOT/.." && pwd)"
WEB_OUTPUT_FILE="$MONOREPO_ROOT/website/lib/codemeta/generated.ts"
ADMIN_OUTPUT_FILE="$MONOREPO_ROOT/admin/src/lib/codemeta/generated.ts"
TMP_DIR="$(mktemp -d)"

MD_FILES=("$MD_DIR/business-status-codes.md" "$MD_DIR/business-type-codes.md" "$MD_DIR/internal-technical-codes.md")
ERROR_MD_FILE="$MD_DIR/error-codes.md"

GO_LABEL_ENUMS=(ProductStatus PostPublishStatus OrderStatus)

GO_REGISTRY_ENUMS=(
    CommonStatus
    ProcurementRunStatus ProcurementStepStatus ProcurementLaneStatus ProcurementArtifactStatus
    ProcurementConfirmationStatus ProcurementRunFailureReason ProcurementErrorReason
    ProcurementLedgerEventType ProcurementArtifactType
    ProcurementRfqPublicationApprovalState ProcurementPublicationAudienceMode ProcurementWishPoolPolicy ProcurementPublicationState
    ProcurementSellerResponseType ProcurementTaxInclusionBasis ProcurementSellerPartyType
    ProcurementSellerResponseStatus ProcurementQuoteAcceptability ProcurementOrderProvisioningState
    ReportStatus ReportTargetType ReportReasonCode ReportResolveAction ModerationActionType
    InvoiceDocumentKind InvoiceCarrierType InvoiceCarrierSelectionMode RefundSource
    CommerceModel CollectionModel FulfillmentMode InvoiceModel
)

ADMIN_ENUMS=(
    ProcurementRunStatus ProcurementStepStatus ProcurementLaneStatus
    ProcurementArtifactStatus ProcurementConfirmationStatus
    ProcurementRfqPublicationApprovalState
    ProcurementRunFailureReason ProcurementErrorReason ProcurementLedgerEventType
    ProcurementArtifactType
    ProcurementPublicationAudienceMode ProcurementPublicationState
    ProcurementSellerResponseType ProcurementTaxInclusionBasis
    ProcurementSellerPartyType ProcurementSellerResponseStatus
    ProcurementQuoteAcceptability ProcurementOrderProvisioningState
    ProcurementWishPoolPolicy
    OrderStatus AfterSaleAppealState PaymentMethod PaymentTransactionStatus RefundStatus
    ShippingMethod ShippingFeePayer WeightUnit ShippingStatus
    CommerceModel CollectionModel FulfillmentMode InvoiceModel
    ShippingType ReceiptStatus
    ProviderSource
    SellerSuspensionReason AfterSalePlatformDecisionOutcome
    ProductStatus ProductPublicationState
    ReportStatus ReportTargetType ReportReasonCode ReportResolveAction
    InvoiceDocumentKind InvoiceCarrierType
)

trap "rm -rf $TMP_DIR" EXIT

parse_markdown() {
    local md_file="$1"
    awk '
    BEGIN { in_section=0; in_table=0; header_parsed=0 }

    /^## / {
        if (in_section) print "==="
        in_section=1; in_table=0; header_parsed=0
        enum_name=substr($0, 4)
        gsub(/[[:space:]]+$/, "", enum_name)
        category=""; iface="CodeMeta"; visible="No"; services=""
        db_field=""; desc=""; special=""; extra=""
        next
    }

    in_section && /^- \*\*/ {
        line=$0
        gsub(/^- \*\*/, "", line)
        idx=index(line, "**:")
        if (idx > 0) {
            key=substr(line, 1, idx-1)
            val=substr(line, idx+3)
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", key)
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
            if (key == "類別") category=val
            else if (key == "介面") iface=val
            else if (key == "前端可見") visible=val
            else if (key == "使用服務") services=val
            else if (key == "DB 儲存欄位") db_field=val
            else if (key == "說明") desc=val
            else if (key == "額外欄位") extra=val
        }
        next
    }

    in_section && /^\|.*\|$/ && /---/ { next }

    in_section && /^\|.*\|$/ && !header_parsed {
        header_parsed=1
        printf "ENUM:%s|%s|%s|%s|%s|%s|%s|%s\n", \
            enum_name, category, iface, visible, services, db_field, desc, special
        in_table=1
        next
    }

    in_table && /^\|.*\|$/ {
        n=split($0, cells, "|")
        name=cells[2]; code=cells[3]; value=cells[4]
        display=cells[5]; description=cells[6]
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", name)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", code)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", display)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", description)
        if (name != "" && name != "Name")
            printf "ROW:%s|%s|%s|%s|%s\n", name, code, value, display, description
        next
    }

    in_section && in_table && !/^\|/ { in_table=0 }
    /^---$/ { in_table=0 }

    END { if (in_section) print "===" }
    ' "$md_file"
}

str_escape() {
    local value="$1"
    value="${value//\\/\\\\}"
    value="${value//\"/\\\"}"
    printf '%s' "$value"
}

parse_error_markdown() {
    local md_file="$1"
    awk '
    BEGIN { in_enum=0; current_section="" }

    /^## GrpcResponseCode$/ {
        in_enum=1
        next
    }

    /^## / && in_enum {
        exit
    }

    !in_enum { next }

    /^### / {
        current_section=substr($0, 5)
        gsub(/[[:space:]]+$/, "", current_section)
        print "SECTION:" current_section
        next
    }

    /^\|.*\|$/ && /---/ { next }

    /^\|.*\|$/ {
        n=split($0, cells, "|")
        name=cells[2]
        code=cells[3]
        message=cells[4]

        gsub(/^[[:space:]]+|[[:space:]]+$/, "", name)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", code)
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", message)

        if (name == "" || name == "Name") next
        if (name !~ /^[A-Z0-9_]+$/) next
        if (code !~ /^[0-9]+$/) next

        printf "ROW:%s|%s|%s\n", name, code, message
    }
    ' "$md_file"
}

to_pascal() {
    echo "$1" | awk '{
        n=split(tolower($0), parts, "_")
        result=""
        for (i=1; i<=n; i++) {
            result = result toupper(substr(parts[i],1,1)) substr(parts[i],2)
        }
        print result
    }'
}

generate_go_file() {
    local parsed_file="$1"
    local output_file="$2"
    local allowlist="${3:-}"
    local regen_flag="${4:---go}"

    mkdir -p "$(dirname "$output_file")"

    {
        echo "// Code generated by generate.sh from CodeMeta Markdown. DO NOT EDIT."
        echo ""
        echo "package codemeta"
        echo ""
    } > "$output_file"

    _go_should_emit() {
        if [[ -z "$allowlist" ]]; then
            [[ "$visible" =~ ^[Yy] ]]
        else
            [[ " $allowlist " == *" $1 "* ]]
        fi
    }

    local enum_name="" desc="" visible=""
    local emitted="|"
    local constants_file="$TMP_DIR/go_constants"

    while IFS= read -r line; do
        if [[ "$line" == "===" ]]; then
            if [[ -n "$enum_name" ]] && _go_should_emit "$enum_name"; then
                _append_go_enum "$enum_name" "$desc" "$constants_file" "$output_file"
                emitted="${emitted}${enum_name}|"
            fi
            enum_name=""
            > "$constants_file"
            continue
        fi

        if [[ "$line" == ENUM:* ]]; then
            local data="${line#ENUM:}"
            IFS='|' read -r enum_name _ _ visible _ _ desc _ <<< "$data"
            > "$constants_file"
            continue
        fi

        if [[ "$line" == ROW:* ]]; then
            echo "${line#ROW:}" >> "$constants_file"
        fi
    done < "$parsed_file"

    if [[ -n "$enum_name" ]] && _go_should_emit "$enum_name"; then
        _append_go_enum "$enum_name" "$desc" "$constants_file" "$output_file"
        emitted="${emitted}${enum_name}|"
    fi

    printf '%s\n' "$(cat "$output_file")" > "${output_file}.tmp" \
        && mv "${output_file}.tmp" "$output_file"

    if [[ -n "$allowlist" ]]; then
        local e
        for e in $allowlist; do
            if [[ "$emitted" != *"|${e}|"* ]]; then
                echo "   ⚠ 解析結果中找不到 ${e}，中止 ${regen_flag} 生成" >&2
                return 1
            fi
        done
    fi
}

_append_go_enum() {
    local enum_name="$1" desc="$2" cfile="$3" ofile="$4"

    {
        echo ""
        echo "type ${enum_name} struct {"
        echo "	Code        string"
        echo "	Value       string"
        echo "	Label       string"
        echo "	Description string"
        echo "}"
        echo ""

        local max_var_len=0
        while IFS='|' read -r name _ _ _ _; do
            local pascal
            pascal=$(to_pascal "$name")
            local vlen=$(( ${#enum_name} + ${#pascal} ))
            [ "$vlen" -gt "$max_var_len" ] && max_var_len=$vlen
        done < "$cfile"
        echo "var ("
        while IFS='|' read -r name code value display description; do
            local pascal
            pascal=$(to_pascal "$name")
            local var_name="${enum_name}${pascal}"
            printf '\t%-*s = %s{Code: "%s", Value: "%s", Label: "%s", Description: "%s"}\n' \
                "$max_var_len" "$var_name" "$enum_name" \
                "$(str_escape "$code")" "$(str_escape "$value")" \
                "$(str_escape "$display")" "$(str_escape "$description")"
        done < "$cfile"
        echo ")"
        echo ""

        echo "var All${enum_name}s = []${enum_name}{"
        while IFS='|' read -r name _ _ _ _; do
            local pascal
            pascal=$(to_pascal "$name")
            echo "	${enum_name}${pascal},"
        done < "$cfile"
        echo "}"
        echo ""

        echo "func ${enum_name}FromCode(code string) (${enum_name}, bool) {"
        echo "	for _, v := range All${enum_name}s {"
        echo "		if v.Code == code {"
        echo "			return v, true"
        echo "		}"
        echo "	}"
        echo "	return ${enum_name}{}, false"
        echo "}"
        echo ""

        echo "func ${enum_name}FromValue(value string) (${enum_name}, bool) {"
        echo "	for _, v := range All${enum_name}s {"
        echo "		if v.Value == value {"
        echo "			return v, true"
        echo "		}"
        echo "	}"
        echo "	return ${enum_name}{}, false"
        echo "}"
        echo ""
    } >> "$ofile"
}

to_snake_upper() {
    echo "$1" | sed -E 's/([a-z0-9])([A-Z])/\1_\2/g; s/([A-Z]+)([A-Z][a-z])/\1_\2/g' | tr '[:lower:]' '[:upper:]'
}

ts_escape() {
    local value="$1"
    value="${value//\\/\\\\}"
    value="${value//\"/\\\"}"
    printf '%s' "$value"
}

generate_ts_file() {
    local parsed_file="$1"
    local output_file="$2"
    local flag="$3"
    local allowlist="$4"

    {
        echo "// Code generated by generate.sh from CodeMeta Markdown. DO NOT EDIT."
        echo ""
    } > "$output_file"

    local enum_name="" desc="" visible=""
    local constants_file="$TMP_DIR/ts_constants"
    local emitted="|"

    _ts_should_emit() {
        local name="$1"
        if [[ -z "$allowlist" ]]; then
            [[ "$visible" =~ ^[Yy] ]]
        else
            [[ " $allowlist " == *" $name "* ]]
        fi
    }

    while IFS= read -r line; do
        if [[ "$line" == "===" ]]; then
            if [[ -n "$enum_name" ]] && _ts_should_emit "$enum_name"; then
                _append_ts_enum "$enum_name" "$desc" "$constants_file" "$output_file"
                emitted="${emitted}${enum_name}|"
            fi
            enum_name=""
            > "$constants_file"
            continue
        fi

        if [[ "$line" == ENUM:* ]]; then
            local data="${line#ENUM:}"
            IFS='|' read -r enum_name _ _ visible _ _ desc _ <<< "$data"
            > "$constants_file"
            continue
        fi

        if [[ "$line" == ROW:* ]]; then
            echo "${line#ROW:}" >> "$constants_file"
        fi
    done < "$parsed_file"

    if [[ -n "$enum_name" ]] && _ts_should_emit "$enum_name"; then
        _append_ts_enum "$enum_name" "$desc" "$constants_file" "$output_file"
        emitted="${emitted}${enum_name}|"
    fi

    if [[ -n "$allowlist" ]]; then
        local e
        for e in $allowlist; do
            if [[ "$emitted" != *"|${e}|"* ]]; then
                echo "   ⚠ 解析結果中找不到 ${e}，中止 ${flag} 生成" >&2
                return 1
            fi
        done
    fi
}

_append_ts_enum() {
    local enum_name="$1" desc="$2" cfile="$3" ofile="$4"
    local snake
    snake=$(to_snake_upper "$enum_name")

    {
        echo "export const ${enum_name} = {"
        while IFS='|' read -r name code value display description; do
            echo "	${name}: \"$(ts_escape "$value")\","
        done < "$cfile"
        echo "} as const;"
        echo "export type ${enum_name}Code = keyof typeof ${enum_name};"
        echo "export type ${enum_name}Value = (typeof ${enum_name})[${enum_name}Code];"
        echo ""

        echo "export const ${snake}_LABEL: Record<string, string> = {"
        local seen_values="|"
        while IFS='|' read -r name code value display description; do
            if [[ "$seen_values" == *"|${value}|"* ]]; then
                continue
            fi
            seen_values="${seen_values}${value}|"
            local clean_display="${display%（終態）}"
            echo "	\"$(ts_escape "$value")\": \"$(ts_escape "$clean_display")\","
        done < "$cfile"
        echo "};"
        echo ""
    } >> "$ofile"
}

generate_go_bizcode() {
    local parsed_error_file="$1"
    local output_file="$2"

    mkdir -p "$(dirname "$output_file")"

    local biz_rows_file="$TMP_DIR/biz_rows.txt"
    > "$biz_rows_file"

    local current_section=""
    while IFS= read -r line; do
        if [[ "$line" == SECTION:* ]]; then
            current_section="${line#SECTION:}"
            continue
        fi
        if [[ "$line" == ROW:* ]]; then
            local data="${line#ROW:}"
            local name code msg
            IFS='|' read -r name code msg <<< "$data"
            if [[ "$code" =~ ^[0-9]+$ ]] && [[ "$code" -ge 1000 ]]; then
                printf '%s|%s|%s|%s\n' "$current_section" "$name" "$code" "$msg" >> "$biz_rows_file"
            fi
        fi
    done < "$parsed_error_file"

    local _s _n _c _m
    while IFS='|' read -r _s _n _c _m; do
        if [[ -z "$_m" ]]; then
            echo "   ⚠ 業務碼 ${_c}（${_n}）沒有 Message，中止 Go 業務碼生成" >&2
            return 1
        fi
    done < "$biz_rows_file"
    if [[ ! -s "$biz_rows_file" ]]; then
        echo "   ⚠ error-codes.md 解析不出任何業務碼（code >= 1000），中止 Go 業務碼生成" >&2
        return 1
    fi

    {
        echo "// Code generated by generate.sh from 錯誤碼.md. DO NOT EDIT."
        echo ""
        echo "package bizcode"
        echo ""
        echo "const ("

        local pascal_file="$TMP_DIR/biz_pascal.txt"
        : > "$pascal_file"
        while IFS='|' read -r section name code msg; do
            printf '%s|%s|%s\n' "$section" "$(to_pascal "$name")" "$code" >> "$pascal_file"
        done < "$biz_rows_file"

        awk -F'|' '
            { s[NR]=$1; p[NR]=$2; c[NR]=$3
              if (length($2) > w[$1]) w[$1] = length($2)
              n = NR }
            END {
                last = ""
                for (i = 1; i <= n; i++) {
                    if (s[i] != last) {
                        if (last != "") print ""
                        last = s[i]
                    }
                    pad = w[s[i]] - length(p[i]); sp = ""
                    for (k = 0; k < pad; k++) sp = sp " "
                    printf "\t%s%s int32 = %s\n", p[i], sp, c[i]
                }
            }
        ' "$pascal_file"

        echo ")"

        local msg_file="$TMP_DIR/biz_messages.txt"
        : > "$msg_file"
        local max_key=0
        while IFS='|' read -r section name code msg; do
            local key="${code}:"
            (( ${#key} > max_key )) && max_key=${#key}
            printf '%s|%s\n' "$key" "$(str_escape "$msg")" >> "$msg_file"
        done < "$biz_rows_file"

        echo ""
        echo "var bizCodeMessages = map[int32]string{"
        while IFS='|' read -r key msg; do
            printf '\t%-*s "%s",\n' "$max_key" "$key" "$msg"
        done < "$msg_file"
        echo "}"
        echo ""
        echo "func Message(code int32) string {"
        echo "	return bizCodeMessages[code]"
        echo "}"
    } > "$output_file"
}

generate_go_media() {
    local parsed_file="$1"
    local output_file="$2"

    mkdir -p "$(dirname "$output_file")"

    local rows_file="$TMP_DIR/media_rows.txt"
    > "$rows_file"
    local enum_desc="" in_target=0 cur_enum="" cur_desc=""

    while IFS= read -r line; do
        if [[ "$line" == "===" ]]; then
            in_target=0; cur_enum=""
            continue
        fi
        if [[ "$line" == ENUM:* ]]; then
            local data="${line#ENUM:}"
            IFS='|' read -r cur_enum _ _ _ _ _ cur_desc _ <<< "$data"
            if [[ "$cur_enum" == "AssetReferenceType" ]]; then
                in_target=1
                enum_desc="$cur_desc"
            else
                in_target=0
            fi
            continue
        fi
        if [[ "$line" == ROW:* && $in_target -eq 1 ]]; then
            echo "${line#ROW:}" >> "$rows_file"
        fi
    done < "$parsed_file"

    if [[ ! -s "$rows_file" ]]; then
        echo "   ⚠ 解析結果中找不到 AssetReferenceType，跳過 Go media 生成" >&2
        return 1
    fi

    local max_name=0 max_val=0
    while IFS='|' read -r name code value display description; do
        local var_name="RefType$(to_pascal "$name")"
        (( ${#var_name} > max_name )) && max_name=${#var_name}
        local quoted="\"${value}\""
        (( ${#quoted} > max_val )) && max_val=${#quoted}
    done < "$rows_file"

    {
        echo "// Code generated by generate.sh from 業務類型碼.md. DO NOT EDIT."
        echo ""
        echo "package media"
        echo ""
        echo "const ("
        while IFS='|' read -r name code value display description; do
            local var_name="RefType$(to_pascal "$name")"
            local quoted="\"${value}\""
            if [[ -n "$description" ]]; then
                printf '\t%-*s = %s\n' "$max_name" "$var_name" "$quoted"
            else
                printf '\t%-*s = %s\n' "$max_name" "$var_name" "$quoted"
            fi
        done < "$rows_file"
        echo ")"
    } > "$output_file"
}

generate_go_labels() {
    local parsed_file="$1"
    local output_file="$2"

    mkdir -p "$(dirname "$output_file")"

    local work="$TMP_DIR/labels"
    rm -rf "$work"
    mkdir -p "$work"

    local cur_enum="" cur_desc="" keep=0 want=""
    while IFS= read -r line; do
        if [[ "$line" == "===" ]]; then
            keep=0; cur_enum=""
            continue
        fi
        if [[ "$line" == ENUM:* ]]; then
            local data="${line#ENUM:}"
            IFS='|' read -r cur_enum _ _ _ _ _ cur_desc _ <<< "$data"
            keep=0
            for want in "${GO_LABEL_ENUMS[@]}"; do
                if [[ "$cur_enum" == "$want" ]]; then keep=1; break; fi
            done
            if [[ $keep -eq 1 ]]; then
                printf '%s\n' "$cur_desc" > "$work/$cur_enum.desc"
                : > "$work/$cur_enum.rows"
            fi
            continue
        fi
        if [[ "$line" == ROW:* && $keep -eq 1 ]]; then
            echo "${line#ROW:}" >> "$work/$cur_enum.rows"
        fi
    done < "$parsed_file"

    local e
    for e in "${GO_LABEL_ENUMS[@]}"; do
        if [[ ! -s "$work/$e.rows" ]]; then
            echo "   ⚠ 解析結果中找不到 ${e}，中止 Go labels 生成" >&2
            return 1
        fi
    done

    {
        echo "// Code generated by generate.sh from CodeMeta Markdown. DO NOT EDIT."
        echo ""
        echo "package codemeta"
    } > "$output_file"

    for e in "${GO_LABEL_ENUMS[@]}"; do
        _append_go_labels_enum "$e" "$work" "$output_file"
    done
}

_append_go_labels_enum() {
    local enum_name="$1" work="$2" ofile="$3"
    local rows="$work/$enum_name.rows"
    local desc
    desc="$(cat "$work/$enum_name.desc")"
    local lower="$(echo "${enum_name:0:1}" | tr '[:upper:]' '[:lower:]')${enum_name:1}"

    if [[ "$desc" == *"。"* ]]; then
        desc="${desc%%。*}。"
    fi

    local numeric=1
    local name code value label description
    while IFS='|' read -r name code value label description; do
        [[ "$value" =~ ^[0-9]+$ ]] || numeric=0
    done < "$rows"

    {
        echo ""

        if [[ $numeric -eq 1 ]]; then
            local max_name=0 max_val=0
            while IFS='|' read -r name code value label description; do
                local var_name="${enum_name}$(to_pascal "$name")"
                (( ${#var_name} > max_name )) && max_name=${#var_name}
                (( ${#value} > max_val )) && max_val=${#value}
            done < "$rows"

            echo "const ("
            while IFS='|' read -r name code value label description; do
                local var_name="${enum_name}$(to_pascal "$name")"
                printf '\t%-*s = %s\n' "$max_name" "$var_name" "$value"
            done < "$rows"
            echo ")"
            echo ""
        fi

        local max_key=0
        while IFS='|' read -r name code value label description; do
            local key="\"$(str_escape "$value")\":"
            (( ${#key} > max_key )) && max_key=${#key}
        done < "$rows"

        echo "var ${lower}Labels = map[string]string{"
        while IFS='|' read -r name code value label description; do
            local key="\"$(str_escape "$value")\":"
            printf '\t%-*s "%s",\n' "$max_key" "$key" "$(str_escape "$label")"
        done < "$rows"
        echo "}"
        echo ""
        echo "func ${enum_name}Label(value string) string {"
        echo "	if l, ok := ${lower}Labels[value]; ok {"
        echo "		return l"
        echo "	}"
        echo "	return value"
        echo "}"
    } >> "$ofile"
}

main() {
    local do_go=0 do_go_errors=0 do_go_media=0 do_go_labels=0 do_go_registry=0 do_web=0 do_admin=0

    for arg in "$@"; do
        case "$arg" in
            --go)         do_go=1 ;;
            --go-errors)  do_go_errors=1 ;;
            --go-media)   do_go_media=1 ;;
            --go-labels)  do_go_labels=1 ;;
            --go-registry) do_go_registry=1 ;;
            --web)        do_web=1 ;;
            --admin)      do_admin=1 ;;
            --all)        do_go=1; do_go_errors=1; do_go_media=1; do_go_labels=1; do_go_registry=1; do_web=1; do_admin=1 ;;
            --help|-h)
                echo "使用方式: $0 [--go] [--go-errors] [--go-media] [--go-labels] [--go-registry] [--web] [--admin] [--all]"
                echo "  --go-errors  生成 Go 業務碼常數（pkg/errors/bizcode/bizcode.go）"
                echo "  --go-media   生成 Go media 引用類型常數（pkg/media/ref_type.go；AssetReferenceType）"
                echo "  --go-labels  生成 Go Value→Label 對照（pkg/codemeta/labels.go；清單見 GO_LABEL_ENUMS）"
                echo "  --go-registry 生成 Go registry 常數（pkg/codemeta/registry.go；清單見 GO_REGISTRY_ENUMS）"
                echo "  --web        生成 Web/TypeScript（website/lib/codemeta/generated.ts；全部前端可見碼表）"
                echo "  --admin      生成 ADM/TypeScript（admin/src/lib/codemeta/generated.ts；清單見 ADMIN_ENUMS）"
                exit 0 ;;
            *)
                echo "❌ 未知參數: $arg"
                exit 1 ;;
        esac
    done

    if [[ $do_go -eq 0 && $do_go_errors -eq 0 && $do_go_media -eq 0 && $do_go_labels -eq 0 && $do_go_registry -eq 0 && $do_web -eq 0 && $do_admin -eq 0 ]]; then
        echo "使用方式: $0 [--go] [--go-errors] [--go-media] [--go-labels] [--go-registry] [--web] [--admin] [--all]"
        exit 1
    fi

    echo "📖 解析 Markdown 檔案..."
    local parsed_file="$TMP_DIR/parsed.txt"
    > "$parsed_file"
    for md_file in "${MD_FILES[@]}"; do
        if [[ -f "$md_file" ]]; then
            parse_markdown "$md_file" >> "$parsed_file"
        else
            echo "   ⚠ 找不到 ${md_file}，跳過"
        fi
    done
    local enum_count
    enum_count=$(grep -c '^ENUM:' "$parsed_file" || true)
    echo "   找到 ${enum_count} 個 Enum 定義"
    local parsed_error_file="$TMP_DIR/parsed_errors.txt"
    if [[ -f "$ERROR_MD_FILE" ]]; then
        parse_error_markdown "$ERROR_MD_FILE" > "$parsed_error_file"
        local error_count
        error_count=$(grep -c '^ROW:' "$parsed_error_file" || true)
        echo "   找到 ${error_count} 個錯誤碼定義"
    else
        > "$parsed_error_file"
        echo "   ⚠ 找不到 ${ERROR_MD_FILE}，跳過錯誤碼生成"
    fi
    echo ""

    if [[ $do_go -eq 1 ]]; then
        mkdir -p "$GO_OUTPUT_DIR"
        echo "🔵 生成 Go 常數定義..."
        generate_go_file "$parsed_file" "$GO_OUTPUT_DIR/code_meta.go"
        gofmt -w "$GO_OUTPUT_DIR/code_meta.go"
        echo "   ✓ internal/platform/codemeta/code_meta.go"
        echo ""
    fi

    if [[ $do_go_errors -eq 1 ]]; then
        echo "🔵 生成 Go 業務碼常數..."
        local parsed_error_file="$TMP_DIR/errors_parsed.txt"
        parse_error_markdown "$ERROR_MD_FILE" > "$parsed_error_file"
        if [[ -s "$parsed_error_file" ]]; then
            generate_go_bizcode "$parsed_error_file" "$GO_ERRORS_OUTPUT_FILE"
            echo "   ✓ pkg/errors/bizcode/bizcode.go"
        else
            echo "   ⚠ 無錯誤碼資料，跳過 Go 業務碼生成"
        fi
        echo ""
    fi

    if [[ $do_go_media -eq 1 ]]; then
        echo "🔵 生成 Go media 引用類型常數..."
        generate_go_media "$parsed_file" "$GO_MEDIA_OUTPUT_FILE"
        echo "   ✓ pkg/media/ref_type.go"
        echo ""
    fi

    if [[ $do_go_labels -eq 1 ]]; then
        echo "🔵 生成 Go CodeMeta Label 對照..."
        generate_go_labels "$parsed_file" "$GO_LABELS_OUTPUT_FILE"
        echo "   ✓ pkg/codemeta/labels.go"
        echo ""
    fi

    if [[ $do_go_registry -eq 1 ]]; then
        echo "🔵 生成 Go CodeMeta registry..."
        generate_go_file "$parsed_file" "$GO_REGISTRY_OUTPUT_FILE" "${GO_REGISTRY_ENUMS[*]}" "--go-registry"
        gofmt -w "$GO_REGISTRY_OUTPUT_FILE"
        echo "   ✓ pkg/codemeta/registry.go"
        echo ""
    fi

    if [[ $do_web -eq 1 ]]; then
        echo "🌐 生成 Web TypeScript Enum..."
        generate_ts_file "$parsed_file" "$WEB_OUTPUT_FILE" "--web" ""
        echo "   ✓ website/lib/codemeta/generated.ts"
        echo ""
    fi

    if [[ $do_admin -eq 1 ]]; then
        echo "🛠  生成 ADM TypeScript Enum..."
        generate_ts_file "$parsed_file" "$ADMIN_OUTPUT_FILE" "--admin" "${ADMIN_ENUMS[*]}"
        echo "   ✓ admin/src/lib/codemeta/generated.ts"
        echo ""
    fi

    echo "✅ 生成完成！"
}

main "$@"
