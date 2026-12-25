package rpc

import (
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func ApplyUpdateMask(dst, src proto.Message, mask *fieldmaskpb.FieldMask) error {
	d, s := dst.ProtoReflect(), src.ProtoReflect()
	targets, err := updateMaskFields(src, mask)
	if err != nil {
		return err
	}
	for _, fd := range targets {
		switch {
		case notWritable(fd):
			continue
		case HasBehavior(fd, annotations.FieldBehavior_IMMUTABLE):
			if !s.Get(fd).Equal(d.Get(fd)) {
				return DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("%s cannot be changed after creation", fd.Name()))
			}
			continue
		}
		if s.Has(fd) {
			d.Set(fd, s.Get(fd))
		} else {
			d.Clear(fd)
		}
	}
	return nil
}

func notWritable(fd protoreflect.FieldDescriptor) bool {
	return HasBehavior(fd, annotations.FieldBehavior_OUTPUT_ONLY) || HasBehavior(fd, annotations.FieldBehavior_IDENTIFIER)
}

func WritableFields(src proto.Message, mask *fieldmaskpb.FieldMask) ([]string, error) {
	desc := src.ProtoReflect().Descriptor()
	var out []string
	add := func(paths ...string) {
		for _, p := range paths {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	paths := mask.GetPaths()
	switch {
	case len(paths) == 0:
		fields := desc.Fields()
		for i := range fields.Len() {
			if fd := fields.Get(i); src.ProtoReflect().Has(fd) {
				add(expandWritable(src.ProtoReflect(), fd, "", modeImplicit)...)
			}
		}
	case len(paths) == 1 && paths[0] == "*":
		fields := desc.Fields()
		for i := range fields.Len() {
			add(expandWritable(src.ProtoReflect(), fields.Get(i), "", modeWildcard)...)
		}
	default:
		for _, p := range paths {
			expanded, err := explicitWritable(desc, p)
			if err != nil {
				return nil, err
			}
			add(expanded...)
		}
	}
	return out, nil
}

func isBranch(fd protoreflect.FieldDescriptor) bool {
	return fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap() && fd.ContainingOneof() != nil && !fd.ContainingOneof().IsSynthetic()
}

type expandMode int

const (
	modeImplicit expandMode = iota
	modeWildcard
)

func expandWritable(msg protoreflect.Message, fd protoreflect.FieldDescriptor, prefix string, mode expandMode) []string {
	if notWritable(fd) || HasBehavior(fd, annotations.FieldBehavior_IMMUTABLE) {
		return nil
	}
	path := prefix + string(fd.Name())
	if !isBranch(fd) {
		return []string{path}
	}
	if mode == modeWildcard && !msg.Has(fd) {
		return nil
	}
	child := msg.Get(fd).Message()
	var out []string
	children := fd.Message().Fields()
	for i := range children.Len() {
		c := children.Get(i)
		if mode == modeImplicit && !child.Has(c) {
			continue
		}
		out = append(out, expandWritable(child, c, path+".", modeWildcard)...)
	}
	return out
}

func explicitWritable(desc protoreflect.MessageDescriptor, path string) ([]string, error) {
	segments := strings.Split(path, ".")
	prefix := ""
	for i, name := range segments {
		fd := desc.Fields().ByName(protoreflect.Name(name))
		if fd == nil {
			return nil, DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("update_mask path %q is not a writable field", path))
		}
		last := i == len(segments)-1
		switch {
		case !last && !isBranch(fd):
			return nil, DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("update_mask path %q is not supported: a nested path may only reach into a oneof message; replace other messages as a whole", path))
		case !last:
			desc = fd.Message()
			prefix += name + "."
			continue
		case notWritable(fd):
			return nil, nil
		case HasBehavior(fd, annotations.FieldBehavior_IMMUTABLE):
			return nil, DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("%s cannot be changed after creation", path))
		case !isBranch(fd):
			return []string{prefix + name}, nil
		}
		var out []string
		children := fd.Message().Fields()
		for j := range children.Len() {
			child := children.Get(j)
			if notWritable(child) {
				continue
			}
			if HasBehavior(child, annotations.FieldBehavior_IMMUTABLE) {
				return nil, DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("%s.%s cannot be changed after creation", path, child.Name()))
			}
			out = append(out, prefix+name+"."+string(child.Name()))
		}
		return out, nil
	}
	return nil, nil
}

func updateMaskFields(src proto.Message, mask *fieldmaskpb.FieldMask) ([]protoreflect.FieldDescriptor, error) {
	s := src.ProtoReflect()
	fields := s.Descriptor().Fields()
	var targets []protoreflect.FieldDescriptor
	switch paths := mask.GetPaths(); {
	case len(paths) == 0:
		s.Range(func(fd protoreflect.FieldDescriptor, _ protoreflect.Value) bool {
			targets = append(targets, fd)
			return true
		})
	case len(paths) == 1 && paths[0] == "*":
		for i := range fields.Len() {
			targets = append(targets, fields.Get(i))
		}
	default:
		for _, p := range paths {
			fd := fields.ByName(protoreflect.Name(p))
			if fd == nil {
				return nil, DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("update_mask path %q is not a writable field (only top-level fields are supported)", p))
			}
			targets = append(targets, fd)
		}
	}
	return targets, nil
}

func HasBehavior(fd protoreflect.FieldDescriptor, b annotations.FieldBehavior) bool {
	bs, _ := proto.GetExtension(fd.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	return slices.Contains(bs, b)
}
