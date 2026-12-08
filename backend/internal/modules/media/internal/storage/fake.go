package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
)

type Fake struct {
	mu      sync.Mutex
	objects map[string]fakeObject
}

type fakeObject struct {
	data         []byte
	contentType  string
	cacheControl string
}

func NewFake() *Fake {
	return &Fake{objects: map[string]fakeObject{}}
}

var _ Store = (*Fake)(nil)

func (f *Fake) PresignPut(_ context.Context, in PresignPutInput) (PresignedPut, error) {
	if err := validatePresign(in); err != nil {
		return PresignedPut{}, err
	}
	return PresignedPut{
		URL:     "https://fake-storage.invalid/" + in.Key,
		Headers: presignHeaders(in),
	}, nil
}

func (f *Fake) Get(_ context.Context, key string) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objects[key]
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(bytes.Clone(o.data))), nil
}

func (f *Fake) Head(_ context.Context, key string) (ObjectInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objects[key]
	if !ok {
		return ObjectInfo{}, ErrNotFound
	}
	return ObjectInfo{Size: int64(len(o.data)), ContentType: o.contentType, CacheControl: o.cacheControl}, nil
}

func (f *Fake) Put(_ context.Context, in PutInput) error {
	if in.Key == "" {
		return errors.New("storage: empty key")
	}
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return err
	}
	if int64(len(data)) != in.Size {
		return ErrSizeMismatch
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	contentType := in.ContentType
	if contentType == "" {
		contentType = DefaultContentType
	}
	f.objects[in.Key] = fakeObject{data: data, contentType: contentType, cacheControl: CacheControlFor(in.Key)}
	return nil
}

func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	return nil
}

func (f *Fake) Keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.objects))
	for k := range f.objects {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (f *Fake) List(_ context.Context, prefix string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}
