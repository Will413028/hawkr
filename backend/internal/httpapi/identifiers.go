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
	if name == paginationField || isIdempotencyKey(field) {
		return false
	}
	if slices.Contains(identifierNames, name) {
		return true
	}
	return slices.ContainsFunc(identifierSuffixes, func(suffix string) bool { return strings.HasSuffix(name, suffix) })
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
