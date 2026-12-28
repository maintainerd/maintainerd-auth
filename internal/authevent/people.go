package authevent

import (
	"context"
	"log/slog"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// PeopleReader names the users of auth events. An event without a name cannot
// answer the first question asked of a sign-in log: who was it?
type PeopleReader interface {
	FindPeople(ctx context.Context, tenantID int64, userIDs []int64) ([]shared.PersonRef, error)
	FindIDsByLoginPrefix(ctx context.Context, tenantID int64, prefix string) ([]int64, error)
}

// NamePeople makes the service name users in what it returns, and lets the
// search find events by login.
func NamePeople(svc AuthEventService, people PeopleReader) AuthEventService {
	if s, ok := svc.(*authEventService); ok {
		s.people = people
	}
	return svc
}

// attachPeople fills Actor and Target of events, which are all of one tenant. A
// user of another tenant (a platform admin) stays unnamed. A log without names
// is better than no log, so a failed lookup is only reported.
func (s *authEventService) attachPeople(ctx context.Context, tenantID int64, events []AuthEventServiceDataResult) {
	if s.people == nil {
		return
	}
	seen := map[int64]bool{}
	ids := []int64{}
	for _, e := range events {
		for _, id := range []*int64{e.ActorUserID, e.TargetUserID} {
			if id != nil && !seen[*id] {
				seen[*id] = true
				ids = append(ids, *id)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	found, err := s.people.FindPeople(ctx, tenantID, ids)
	if err != nil {
		slog.WarnContext(ctx, "auth events: naming users failed", "error", err)
		return
	}
	byID := make(map[int64]*shared.PersonRef, len(found))
	for i := range found {
		byID[found[i].UserID] = &found[i]
	}
	for i := range events {
		if id := events[i].ActorUserID; id != nil {
			events[i].Actor = byID[*id]
		}
		if id := events[i].TargetUserID; id != nil {
			events[i].Target = byID[*id]
		}
	}
}

// searchedPeople are the users a search term may mean, so that typing an email
// finds that person's events.
func (s *authEventService) searchedPeople(ctx context.Context, filter AuthEventRepositoryGetFilter) []int64 {
	if s.people == nil || filter.TenantID == nil || filter.Search == nil || *filter.Search == "" {
		return nil
	}
	ids, err := s.people.FindIDsByLoginPrefix(ctx, *filter.TenantID, *filter.Search)
	if err != nil {
		slog.WarnContext(ctx, "auth events: searching users failed", "error", err)
		return nil
	}
	return ids
}

// csvPerson is the login and id columns of the export.
func csvPerson(p *shared.PersonRef) (login, id string) {
	if p == nil {
		return "", ""
	}
	return p.Login, p.UserUUID.String()
}

// csvCell keeps a spreadsheet from running a value as a formula. The user agent
// of a failed sign-in is whatever a stranger sent (OWASP CSV injection).
func csvCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}
