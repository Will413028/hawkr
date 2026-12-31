package httpapi

import (
	"slices"
	"strings"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var identifierNames = []string{"id", "ids", "token"}

var identifierSuffixes = []string{"_id", "_ids", "_no", "_nos", "_token", "_tokens", "_handle"}

var textIdentifierSuffixes = []string{"_code", "_codes", "_key", "_keys", "_ref", "_refs"}

var notIdentifierNames = []string{"currency_code", "idempotency_key", "postal_code", "reason_code", "region_code"}

const paginationField = "page_token"

var idempotencyKeyNames = []string{"request_id", "client_request_id"}

func identifierPaths(message protoreflect.MessageDescriptor) []string {
	var out []string
	walkIdentifiers(message, "", map[protoreflect.FullName]bool{}, &out)
	slices.Sort(out)
	return out
}

func walkIdentifiers(message protoreflect.MessageDescriptor, prefix string, seen map[protoreflect.FullName]bool, out *[]string) {
	if seen[message.FullName()] {
		return
	}
	seen[message.FullName()] = true
	defer delete(seen, message.FullName())
	fields := message.Fields()
	for i := range fields.Len() {
		field := fields.Get(i)
		if isOutputOnly(field) {
			continue
		}
		path := prefix + string(field.Name())
		if isIdentifierField(field) {
			*out = append(*out, path)
		}
		nested := field
		if field.IsMap() {
			nested = field.MapValue()
		}
		if nested.Kind() != protoreflect.MessageKind && nested.Kind() != protoreflect.GroupKind {
			continue
		}
		child := nested.Message()
		if strings.HasPrefix(string(child.FullName()), "google.protobuf.") {
			continue
		}
		walkIdentifiers(child, path+".", seen, out)
	}
}

func isIdentifierField(field protoreflect.FieldDescriptor) bool {
	if field.IsMap() && field.MapKey().Kind() == protoreflect.StringKind {
		return true
	}
	name := string(field.Name())
	if name == paginationField || isIdempotencyKey(field) || slices.Contains(notIdentifierNames, name) {
		return false
	}
	if slices.Contains(identifierNames, name) {
		return true
	}
	suffixed := func(suffix string) bool { return strings.HasSuffix(name, suffix) }
	return slices.ContainsFunc(identifierSuffixes, suffixed) ||
		field.Kind() == protoreflect.StringKind && slices.ContainsFunc(textIdentifierSuffixes, suffixed)
}

func isOutputOnly(field protoreflect.FieldDescriptor) bool {
	behaviors, _ := proto.GetExtension(field.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	return slices.Contains(behaviors, annotations.FieldBehavior_OUTPUT_ONLY)
}

func isIdempotencyKey(field protoreflect.FieldDescriptor) bool {
	if !slices.Contains(idempotencyKeyNames, string(field.Name())) {
		return false
	}
	info, _ := proto.GetExtension(field.Options(), annotations.E_FieldInfo).(*annotations.FieldInfo)
	return info.GetFormat() == annotations.FieldInfo_UUID4
}

func staleNotIdentifiers(descriptors []protoreflect.ServiceDescriptor) []string {
	seen := map[string]bool{}
	visited := map[protoreflect.FullName]bool{}
	var walk func(protoreflect.MessageDescriptor)
	walk = func(message protoreflect.MessageDescriptor) {
		if visited[message.FullName()] {
			return
		}
		visited[message.FullName()] = true
		fields := message.Fields()
		for i := range fields.Len() {
			field := fields.Get(i)
			if isOutputOnly(field) {
				continue
			}
			seen[string(field.Name())] = true
			if field.IsMap() {
				field = field.MapValue()
			}
			if field.Kind() == protoreflect.MessageKind || field.Kind() == protoreflect.GroupKind {
				walk(field.Message())
			}
		}
	}
	for _, svc := range descriptors {
		methods := svc.Methods()
		for i := range methods.Len() {
			walk(methods.Get(i).Input())
		}
	}
	var out []string
	for _, name := range notIdentifierNames {
		if !seen[name] {
			out = append(out, "不是識別碼的清單列了請求裡沒有的欄位 "+name)
		}
	}
	return out
}
