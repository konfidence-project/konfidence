package content

import (
	"context"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
	kompref "github.com/konfidence-project/konfidence/pkg/ocm/compref"
	"golang.org/x/sync/singleflight"
)

type cacheEntry[T any] struct {
	val       T
	expiresAt time.Time
}

type contentCache[T any] struct {
	cache *lru.Cache[string, cacheEntry[T]]
	group singleflight.Group
	fetch func(context.Context, string) (T, error)
}

func (c *contentCache[T]) get(ctx context.Context, rawOcmRef string, r *cachingReader) (T, error) {
	if entry, ok := c.cache.Get(rawOcmRef); ok && !r.isExpired(entry.expiresAt) {
		return entry.val, nil
	}

	ch := c.group.DoChan(rawOcmRef, func() (any, error) {
		fetchCtx := context.WithoutCancel(ctx)
		val, err := c.fetch(fetchCtx, rawOcmRef)
		if err != nil {
			var zero T
			return zero, err
		}
		if expiresAt, shouldCache := r.cacheDecision(rawOcmRef); shouldCache {
			c.cache.Add(rawOcmRef, cacheEntry[T]{val: val, expiresAt: expiresAt})
		}
		return val, nil
	})

	select {
	case res := <-ch:
		if res.Err != nil {
			var zero T
			return zero, res.Err
		}
		return res.Val.(T), nil
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

type cachingReader struct {
	inner         Reader
	vectorCache   *contentCache[VectorContent]
	artifactCache *contentCache[ArtifactContent]
	tagTTL        time.Duration
	clock         func() time.Time
}

func NewCachingReader(inner Reader, size int, tagTTL time.Duration) (Reader, error) {
	if size <= 0 {
		return inner, nil
	}
	vectorLruCache, err := lru.New[string, cacheEntry[VectorContent]](size)
	if err != nil {
		return nil, err
	}
	artifactLruCache, err := lru.New[string, cacheEntry[ArtifactContent]](size)
	if err != nil {
		return nil, err
	}
	return &cachingReader{
		inner: inner,
		vectorCache: &contentCache[VectorContent]{
			cache: vectorLruCache,
			fetch: inner.GetVectorContent,
		},
		artifactCache: &contentCache[ArtifactContent]{
			cache: artifactLruCache,
			fetch: inner.GetArtifactContent,
		},
		tagTTL: tagTTL,
		clock:  time.Now,
	}, nil
}

func (r *cachingReader) GetVectorContent(ctx context.Context, rawOcmRef string) (VectorContent, error) {
	return r.vectorCache.get(ctx, rawOcmRef, r)
}

func (r *cachingReader) GetArtifactContent(ctx context.Context, rawOcmRef string) (ArtifactContent, error) {
	return r.artifactCache.get(ctx, rawOcmRef, r)
}

func (r *cachingReader) isExpired(expiresAt time.Time) bool {
	return !expiresAt.IsZero() && expiresAt.Before(r.clock())
}

func (r *cachingReader) cacheDecision(rawOcmRef string) (expiresAt time.Time, shouldCache bool) {
	parsed, err := kompref.Parse(rawOcmRef)
	if err == nil && parsed != nil && (parsed.Digest != "" || kompref.IsSemver(parsed.Version)) {
		return time.Time{}, true
	}
	if r.tagTTL <= 0 {
		return time.Time{}, false
	}
	return r.clock().Add(r.tagTTL), true
}
