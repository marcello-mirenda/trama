package goal

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"
)

var ErrInvalidComment = errors.New("invalid or outdated review comment")

const (
	commentDraft    = "draft"
	commentSent     = "sent"
	commentResolved = "resolved"
)

type ReviewComment struct {
	ID       string          `json:"id"`
	Revision string          `json:"revision"`
	Path     string          `json:"path"`
	Location CommentLocation `json:"location"`
	Text     string          `json:"text"`
	Status   string          `json:"status"`
}

type CommentLocation struct {
	Line *struct {
		Side   string `json:"side"`
		Number int    `json:"number"`
	} `json:"line,omitempty"`
	Hunk *struct {
		Base     CommentSpan `json:"base"`
		Proposed CommentSpan `json:"proposed"`
	} `json:"hunk,omitempty"`
}

type CommentSpan struct {
	Start int `json:"start"`
	Count int `json:"count"`
}

func (l CommentLocation) valid() bool {
	if l.Line != nil && l.Hunk == nil {
		return (l.Line.Side == "base" || l.Line.Side == "proposed") && l.Line.Number > 0
	}
	if l.Hunk != nil && l.Line == nil {
		valid := func(span CommentSpan) bool {
			return span.Start >= 0 && span.Count >= 0 && (span.Count == 0 || span.Start > 0 && span.Start <= math.MaxInt-(span.Count-1))
		}
		return valid(l.Hunk.Base) && valid(l.Hunk.Proposed)
	}
	return false
}

func (s *Service) SaveComment(id string, comment ReviewComment) (Info, error) {
	if len(comment.ID) != 36 || len(comment.Text) > MaxPromptBytes || strings.TrimSpace(comment.Text) == "" ||
		!comment.Location.valid() {
		return Info{}, ErrInvalidComment
	}
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.info.State != inReview {
		return Info{}, ErrClosedGoal
	}
	comments := slices.Clone(g.info.ReviewComments)
	index := slices.IndexFunc(comments, func(existing ReviewComment) bool { return existing.ID == comment.ID })
	if index >= 0 {
		existing := comments[index]
		if existing.Revision != comment.Revision || existing.Path != comment.Path || !reflect.DeepEqual(existing.Location, comment.Location) {
			return Info{}, ErrInvalidComment
		}
		if existing.Status == commentDraft {
			if comment.Status != commentDraft || comment.Revision != g.reviewed {
				return Info{}, ErrInvalidComment
			}
		} else if comment.Text != existing.Text || (comment.Status != commentSent && comment.Status != commentResolved) {
			return Info{}, ErrInvalidComment
		}
		comments[index] = comment
	} else {
		if comment.Status != commentDraft || g.reviewed == "" || comment.Revision != g.reviewed ||
			!slices.ContainsFunc(g.info.Files, func(file File) bool { return file.Path == comment.Path }) {
			return Info{}, ErrInvalidComment
		}
		comments = append(comments, comment)
	}
	return s.saveComments(g, comments)
}

func (s *Service) RemoveComment(id, commentID string) (Info, error) {
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.info.State != inReview {
		return Info{}, ErrClosedGoal
	}
	comments := slices.DeleteFunc(slices.Clone(g.info.ReviewComments), func(comment ReviewComment) bool {
		return comment.ID == commentID && comment.Status == commentDraft
	})
	return s.saveComments(g, comments)
}

func (s *Service) saveComments(g *execution, comments []ReviewComment) (Info, error) {
	updated := g.info
	updated.ReviewComments = comments
	updated.UpdatedAt = max(updated.UpdatedAt+1, time.Now().UnixMilli())
	if err := s.record(&updated); err != nil {
		return Info{}, err
	}
	g.info.ReviewComments, g.info.UpdatedAt, g.info.Warning = updated.ReviewComments, updated.UpdatedAt, updated.Warning
	return g.info, nil
}

func (g *execution) sentComments(revision string, ids []string) ([]ReviewComment, error) {
	comments := slices.Clone(g.info.ReviewComments)
	for _, id := range ids {
		index := slices.IndexFunc(comments, func(comment ReviewComment) bool {
			return comment.ID == id && comment.Status == commentDraft && comment.Revision == revision
		})
		if index < 0 {
			return nil, ErrInvalidComment
		}
		comments[index].Status = commentSent
	}
	return comments, nil
}

func withoutDrafts(comments []ReviewComment) []ReviewComment {
	return slices.DeleteFunc(slices.Clone(comments), func(comment ReviewComment) bool {
		return comment.Status == commentDraft
	})
}
