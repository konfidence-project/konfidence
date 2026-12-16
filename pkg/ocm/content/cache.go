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

// ContentCache holds the process-scoped LRU and singleflight state for OCM
// content. It is safe for concurrent use. Build once at startup and share
// across requests; pass a per-request Reader to WrapReader to get a Reader
// that serves cache hits and delegates misses to that request's inner reader.
type ContentCache struct {
	vectorCache   *refCache[VectorContent]
	artifactCache *refCache[ArtifactContent]
	tagTTL        time.Duration
	// maxTTL caps the lifetime of every entry regardless of ref type, bounding
	// the window during which revoked registry credentials still serve cached
	// content. Zero means no cap (digest-pinned and semver refs never expire).
	maxTTL time.Duration
	clock  func() time.Time
}

type refCache[T any] struct {
	lru   *lru.Cache[string, cacheEntry[T]]
	group singleflight.Group
}

// NewContentCache creates a process-scoped cache. size ≤ 0 disables caching
// (WrapReader returns the inner reader unwrapped). tagTTL ≤ 0 disables caching
// of floating tags; digest-pinned and semver refs are always cached without TTL
// unless maxTTL is set. maxTTL ≤ 0 means no upper bound on entry lifetime.
func NewContentCache(size int, tagTTL, maxTTL time.Duration) (*ContentCache, error) {
	if size <= 0 {
		return nil, nil
	}
	vectorLRU, err := lru.New[string, cacheEntry[VectorContent]](size)
	if err != nil {
		return nil, err
	}
	artifactLRU, err := lru.New[string, cacheEntry[ArtifactContent]](size)
	if err != nil {
		return nil, err
	}
	return &ContentCache{
		vectorCache:   &refCache[VectorContent]{lru: vectorLRU},
		artifactCache: &refCache[ArtifactContent]{lru: artifactLRU},
		tagTTL:        tagTTL,
		maxTTL:        maxTTL,
		clock:         time.Now,
	}, nil
}

// WrapReader returns a Reader that checks the cache before delegating to inner.
// projectID scopes all cache keys so entries from one project are never served
// to another. If c is nil, inner is returned unchanged.
func (c *ContentCache) WrapReader(inner Reader, projectID string) Reader {
	if c == nil {
		return inner
	}
	return &cachingReader{cache: c, inner: inner, projectID: projectID}
}

type cachingReader struct {
	cache     *ContentCache
	inner     Reader
	projectID string
}

func (r *cachingReader) cacheKey(rawOcmRef string) string {
	return r.projectID + "\x00" + rawOcmRef
}

func (r *cachingReader) GetVectorContent(ctx context.Context, rawOcmRef string) (VectorContent, error) {
	return get(ctx, r.cache.vectorCache, r.cacheKey(rawOcmRef), rawOcmRef, r.cache, func(ctx context.Context) (VectorContent, error) {
		return r.inner.GetVectorContent(ctx, rawOcmRef)
	})
}

func (r *cachingReader) GetArtifactContent(ctx context.Context, rawOcmRef string) (ArtifactContent, error) {
	return get(ctx, r.cache.artifactCache, r.cacheKey(rawOcmRef), rawOcmRef, r.cache, func(ctx context.Context) (ArtifactContent, error) {
		return r.inner.GetArtifactContent(ctx, rawOcmRef)
	})
}

func get[T any](ctx context.Context, rc *refCache[T], cacheKey, rawOcmRef string, c *ContentCache, fetch func(context.Context) (T, error)) (T, error) {
	if entry, ok := rc.lru.Get(cacheKey); ok && !c.isExpired(entry.expiresAt) {
		return entry.val, nil
	}

	ch := rc.group.DoChan(cacheKey, func() (any, error) {
		fetchCtx := context.WithoutCancel(ctx)
		val, err := fetch(fetchCtx)
		if err != nil {
			var zero T
			return zero, err
		}
		if expiresAt, shouldCache := c.cacheDecision(rawOcmRef); shouldCache {
			rc.lru.Add(cacheKey, cacheEntry[T]{val: val, expiresAt: expiresAt})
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

func (c *ContentCache) isExpired(expiresAt time.Time) bool {
	return !expiresAt.IsZero() && expiresAt.Before(c.clock())
}

func (c *ContentCache) cacheDecision(rawOcmRef string) (expiresAt time.Time, shouldCache bool) {
	parsed, err := kompref.Parse(rawOcmRef)
	if err == nil && parsed != nil && (parsed.Digest != "" || kompref.IsSemver(parsed.Version)) {
		if c.maxTTL > 0 {
			return c.clock().Add(c.maxTTL), true
		}
		return time.Time{}, true
	}
	if c.tagTTL <= 0 {
		return time.Time{}, false
	}
	ttl := c.tagTTL
	if c.maxTTL > 0 && c.maxTTL < ttl {
		ttl = c.maxTTL
	}
	return c.clock().Add(ttl), true
}

// NewCachingReader is kept for backward compatibility with tests and direct use.
// For the per-request credential model, prefer NewContentCache + WrapReader.
func NewCachingReader(inner Reader, size int, tagTTL time.Duration) (Reader, error) {
	cache, err := NewContentCache(size, tagTTL, 0)
	if err != nil {
		return nil, err
	}
	return cache.WrapReader(inner, ""), nil
}
