package git

import (
	"context"
	"maps"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Ref is one branch or one tag pattern that a source follows (scanner spec §5).
// Exactly one field is set. A tag pattern is a glob over the tag name, as in path.Match.
type Ref struct {
	Branch     string
	TagPattern string
}

// Tip is the commit that a Ref points at now.
type Tip struct {
	Ref        Ref
	MatchedRef string // the branch, or the matching tag
	Commit     string
}

// List asks the remote for the tips of refs with protocol version 2. It never
// fetches objects.
func (s *Scan) List(ctx context.Context, remote Remote, refs []Ref) ([]Tip, error) {
	var prefixes []string
	for _, r := range refs {
		if r.Branch != "" {
			prefixes = append(prefixes, "refs/heads/"+r.Branch)
		} else {
			prefixes = append(prefixes, "refs/tags/*")
		}
	}
	out, err := s.run(ctx, remote, cmd{
		pre:     []string{"ls-remote", "--"},
		post:    prefixes,
		dir:     s.dir,
		timeout: s.c.set.ListTimeout,
		limit:   LimitListTimeout,
		listMax: s.c.set.ListSize,
	})
	if err != nil {
		return nil, err
	}

	branches := map[string]string{}
	tags := map[string]string{}
	peeled := map[string]string{}
	for line := range strings.SplitSeq(string(out), "\n") {
		sha, name, ok := strings.Cut(line, "\t")
		if !ok || !isCommitID(sha) {
			continue
		}
		switch {
		case strings.HasPrefix(name, "refs/heads/"):
			branches[strings.TrimPrefix(name, "refs/heads/")] = sha
		case strings.HasPrefix(name, "refs/tags/") && strings.HasSuffix(name, "^{}"):
			peeled[strings.TrimSuffix(strings.TrimPrefix(name, "refs/tags/"), "^{}")] = sha
		case strings.HasPrefix(name, "refs/tags/"):
			tags[strings.TrimPrefix(name, "refs/tags/")] = sha
		}
	}
	// An annotated tag lists the tag object first and its commit as "^{}".
	maps.Copy(tags, peeled)

	tips := make([]Tip, 0, len(refs))
	for _, r := range refs {
		if r.Branch != "" {
			sha, ok := branches[r.Branch]
			if !ok {
				return nil, &Error{Code: codeNoMatchingRef, Param: r.Branch}
			}
			tips = append(tips, Tip{Ref: r, MatchedRef: r.Branch, Commit: sha})
			continue
		}
		var best *semver
		var bestName string
		for name := range tags {
			if ok, err := path.Match(r.TagPattern, name); err != nil || !ok {
				continue
			}
			v, ok := parseSemver(name)
			if !ok {
				continue
			}
			if best == nil || v.compare(*best) > 0 {
				best, bestName = &v, name
			}
		}
		if best == nil {
			return nil, &Error{Code: codeNoMatchingRef, Param: r.TagPattern}
		}
		tips = append(tips, Tip{Ref: r, MatchedRef: bestName, Commit: tags[bestName]})
	}
	return tips, nil
}

func isCommitID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// semver is a semantic version 2.0.0 without its build metadata, which has no precedence.
type semver struct {
	major, minor, patch uint64
	pre                 []string
}

var semverRE = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+[0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*)?$`)

func parseSemver(tag string) (semver, bool) {
	m := semverRE.FindStringSubmatch(tag)
	if m == nil {
		return semver{}, false
	}
	var v semver
	for i, dst := range []*uint64{&v.major, &v.minor, &v.patch} {
		n, err := strconv.ParseUint(m[i+1], 10, 64)
		if err != nil {
			return semver{}, false
		}
		*dst = n
	}
	if m[4] != "" {
		v.pre = strings.Split(m[4], ".")
	}
	return v, true
}

func (a semver) compare(b semver) int {
	for _, p := range [][2]uint64{{a.major, b.major}, {a.minor, b.minor}, {a.patch, b.patch}} {
		if p[0] != p[1] {
			if p[0] < p[1] {
				return -1
			}
			return 1
		}
	}
	// A release outranks its own prereleases.
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		if c := comparePre(a.pre[i], b.pre[i]); c != 0 {
			return c
		}
	}
	return max(-1, min(1, len(a.pre)-len(b.pre)))
}

func comparePre(a, b string) int {
	an, aerr := strconv.ParseUint(a, 10, 64)
	bn, berr := strconv.ParseUint(b, 10, 64)
	switch {
	case aerr == nil && berr == nil:
		if an == bn {
			return 0
		}
		if an < bn {
			return -1
		}
		return 1
	case aerr == nil:
		return -1 // numeric identifiers rank below alphanumeric ones
	case berr == nil:
		return 1
	}
	return strings.Compare(a, b)
}
