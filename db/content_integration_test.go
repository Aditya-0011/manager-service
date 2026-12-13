//go:build integration

package db_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"manager/controller/portfolio"
	"manager/controller/user"
	"manager/controller/userdata"
	"manager/internal/faults"

	"github.com/Aditya-0011/common/contracts/go/manager"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/proto"
)

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func technologyIDs(technologies []*manager.TechnologySummary) []int32 {
	ids := make([]int32, 0, len(technologies))
	for _, technology := range technologies {
		ids = append(ids, technology.GetId())
	}
	slices.Sort(ids)
	return ids
}

func TestProjects(t *testing.T) {
	admin, service := setup(t)
	server := portfolio.NewServer(service)
	ctx := context.Background()

	golang := addTechnology(t, server, 1, "Go")
	redis := addTechnology(t, server, 1, "Redis")
	foreign := addTechnology(t, server, 2, "C#")

	id := addProject(t, server, 1, "Platform", golang, golang, redis)
	if got := technologyIDs(listProjects(t, server, 1)[0].GetTechnologies()); !slices.Equal(got, []int32{golang, redis}) {
		t.Fatalf("technologies %v", got)
	}

	for name, technology := range map[string]int32{"another user's": foreign, "missing": 9999} {
		_, err := server.CreateProject(ctx, &manager.ProjectCreateRequest{
			UserId: 1, Name: "Bad", Description: "d", ImageUrl: "https://example.com/a.png", Technologies: []int32{golang, technology},
		})
		if !errors.Is(err, faults.ErrInvalidReference) {
			t.Errorf("%s technology: %v", name, err)
		}
	}
	if got := count(t, admin, "project"); got != 1 {
		t.Fatalf("a refused project was stored: %d rows", got)
	}

	update := &manager.ProjectUpdateRequest{
		UserId: 1, Id: id, Name: "Platform 2", Description: "New", ImageUrl: "https://example.com/b.png",
		GithubUrl: proto.String("https://github.com/example"), Technologies: []int32{redis}, Featured: true,
	}
	if _, err := server.UpdateProject(ctx, update); err != nil {
		t.Fatal(err)
	}
	project := listProjects(t, server, 1)[0]
	if project.GetName() != "Platform 2" || !project.GetFeatured() || project.GetGithubUrl() != "https://github.com/example" ||
		!slices.Equal(technologyIDs(project.GetTechnologies()), []int32{redis}) {
		t.Fatalf("updated project %v", project)
	}

	update.Technologies = []int32{foreign}
	update.Name = "Not saved"
	if _, err := server.UpdateProject(ctx, update); !errors.Is(err, faults.ErrInvalidReference) {
		t.Fatalf("update with another user's technology: %v", err)
	}
	if got := listProjects(t, server, 1)[0].GetName(); got != "Platform 2" {
		t.Fatalf("refused update changed the name to %q", got)
	}

	update.UserId, update.Technologies = 2, nil
	if _, err := server.UpdateProject(ctx, update); !errors.Is(err, faults.ErrProjectNotFound) {
		t.Fatalf("other user's update: %v", err)
	}
	if _, err := server.DeleteProject(ctx, &manager.DeleteRequest{UserId: 2, Id: id}); !errors.Is(err, faults.ErrProjectNotFound) {
		t.Fatalf("other user's delete: %v", err)
	}

	if _, err := server.DeleteTechnology(ctx, &manager.DeleteRequest{UserId: 1, Id: redis}); err != nil {
		t.Fatal(err)
	}
	if got := listProjects(t, server, 1)[0].GetTechnologies(); len(got) != 0 {
		t.Fatalf("deleted technology is still linked: %v", got)
	}

	if _, err := server.DeleteProject(ctx, &manager.DeleteRequest{UserId: 1, Id: id}); err != nil {
		t.Fatal(err)
	}
	expectCounts(t, admin, map[string]int{"project": 0, "technology_project": 0, "technology": 2})
}

func TestExperiences(t *testing.T) {
	admin, service := setup(t)
	server := portfolio.NewServer(service)
	ctx := context.Background()

	golang := addTechnology(t, server, 1, "Go")
	foreignTechnology := addTechnology(t, server, 2, "C#")
	project := addProject(t, server, 1, "Platform", golang)
	foreignProject := addProject(t, server, 2, "Other")

	create := func(positions []*manager.PositionCreate, technologies ...int32) error {
		_, err := server.CreateExperience(ctx, &manager.ExperienceCreateRequest{
			UserId: 1, Company: "Company", Positions: positions, Technologies: technologies,
		})
		return err
	}
	position := func(start, end string, projects ...int32) *manager.PositionCreate {
		return &manager.PositionCreate{Role: "Engineer", Start: start, End: proto.String(end), WorkDone: "Work", Projects: projects}
	}

	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"no positions", create(nil), faults.ErrInvalidPositions},
		{"another user's technology", create([]*manager.PositionCreate{position("2023-01", "2023-06")}, foreignTechnology), faults.ErrInvalidReference},
		{"another user's project", create([]*manager.PositionCreate{position("2023-01", "2023-06", foreignProject)}), faults.ErrInvalidReference},
	} {
		if !errors.Is(tc.err, tc.want) {
			t.Errorf("%s: %v", tc.name, tc.err)
		}
	}
	expectCounts(t, admin, map[string]int{"experience": 0, "position": 0, "project_position": 0, "technology_experience": 0})

	if err := create([]*manager.PositionCreate{
		position("2022-01", "2022-12", project, project),
		position("2022-10", "2023-02"),
	}, golang, golang); err != nil {
		t.Fatal(err)
	}
	experience := listExperiences(t, server, 1)[0]
	if experience.GetStart() != "2022-01" || experience.GetEnd() != "2023-02" || experience.GetTenure() != "1 yr 2 mos" {
		t.Fatalf("overlapping positions: %s to %s, %q", experience.GetStart(), experience.GetEnd(), experience.GetTenure())
	}
	if !slices.Equal(technologyIDs(experience.GetTechnologies()), []int32{golang}) || len(experience.GetPositions()) != 2 {
		t.Fatalf("created experience %v", experience)
	}
	later, earlier := experience.GetPositions()[0], experience.GetPositions()[1]
	if earlier.GetStart() != "2022-01" || len(earlier.GetProjects()) != 1 || earlier.GetProjects()[0].GetId() != project || len(later.GetProjects()) != 0 {
		t.Fatalf("positions %v", experience.GetPositions())
	}

	update := func(userID int32, positions ...*manager.PositionUpdate) error {
		_, err := server.UpdateExperience(ctx, &manager.ExperienceUpdateRequest{
			UserId: userID, Id: experience.GetId(), Company: "Renamed", Positions: positions,
		})
		return err
	}
	kept := func(id int32) *manager.PositionUpdate {
		return &manager.PositionUpdate{Id: proto.Int32(id), Role: "Lead", Start: "2022-01", End: proto.String("2022-06"), WorkDone: "Work"}
	}

	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"unknown position", update(1, kept(9999)), faults.ErrInvalidReference},
		{"same position twice", update(1, kept(earlier.GetId()), kept(earlier.GetId())), faults.ErrInvalidPositions},
		{"other user", update(2, kept(earlier.GetId())), faults.ErrExperienceNotFound},
	} {
		if !errors.Is(tc.err, tc.want) {
			t.Errorf("%s: %v", tc.name, tc.err)
		}
	}
	if got := listExperiences(t, server, 1)[0]; got.GetCompany() != "Company" || len(got.GetPositions()) != 2 {
		t.Fatalf("a refused update changed the experience: %v", got)
	}

	added := &manager.PositionUpdate{Role: "Architect", Start: "2024-01", WorkDone: "Work", Projects: []int32{project}}
	if err := update(1, kept(earlier.GetId()), added); err != nil {
		t.Fatal(err)
	}
	updated := listExperiences(t, server, 1)[0]
	if updated.GetCompany() != "Renamed" || updated.GetEnd() != "Present" || updated.GetTenure() == "" || len(updated.GetTechnologies()) != 0 {
		t.Fatalf("updated experience %v", updated)
	}
	if got := updated.GetPositions(); len(got) != 2 || got[0].GetRole() != "Architect" || got[0].GetEnd() != "Present" ||
		got[1].GetId() != earlier.GetId() || got[1].GetRole() != "Lead" || len(got[1].GetProjects()) != 0 {
		t.Fatalf("updated positions %v", got)
	}
	expectCounts(t, admin, map[string]int{"position": 2, "project_position": 1, "technology_experience": 0})

	if _, err := server.DeleteProject(ctx, &manager.DeleteRequest{UserId: 1, Id: project}); err != nil {
		t.Fatal(err)
	}
	expectCounts(t, admin, map[string]int{"project_position": 0})

	remove := &manager.DeleteRequest{UserId: 2, Id: experience.GetId()}
	if _, err := server.DeleteExperience(ctx, remove); !errors.Is(err, faults.ErrExperienceNotFound) {
		t.Fatalf("other user's delete: %v", err)
	}
	remove.UserId = 1
	if _, err := server.DeleteExperience(ctx, remove); err != nil {
		t.Fatal(err)
	}
	expectCounts(t, admin, map[string]int{"experience": 0, "position": 0, "technology": 2})
}

func TestMessages(t *testing.T) {
	_, service := setup(t)
	server := portfolio.NewServer(service)
	ctx := context.Background()

	send := func(userID int32, email, message string) error {
		_, err := server.AddMessage(ctx, &manager.AddMessageRequest{UserId: userID, Name: "Visitor", Email: email, Message: message})
		return err
	}
	list := func(userID int32) []*manager.Message {
		t.Helper()
		res, err := server.GetMessages(ctx, &manager.SimpleRequest{UserId: userID})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetMessages()
	}

	for i, email := range []string{"Visitor@Example.com", "visitor@example.com", "VISITOR@example.com"} {
		if err := send(1, email, fmt.Sprintf("message %d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if err := send(1, "visitor@example.com", "message 4"); !errors.Is(err, faults.ErrMessageLimit) {
		t.Fatalf("fourth message: %v", err)
	}
	threads := list(1)
	if len(threads) != 1 || threads[0].GetEmail() != "visitor@example.com" ||
		!slices.Equal(threads[0].GetMessage(), []string{"message 1", "message 2", "message 3"}) {
		t.Fatalf("threads %v", threads)
	}

	if err := send(2, "visitor@example.com", "hello"); err != nil {
		t.Fatalf("the limit is shared between owners: %v", err)
	}
	if err := send(1, "other@example.com", "newer"); err != nil {
		t.Fatal(err)
	}
	if got := list(1); len(got) != 2 || got[0].GetEmail() != "other@example.com" {
		t.Fatalf("newest thread is not first: %v", got)
	}

	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = send(3, "busy@example.com", fmt.Sprint(i)) })
	}
	wg.Wait()
	accepted := 0
	for _, err := range errs {
		if err == nil {
			accepted++
		} else if !errors.Is(err, faults.ErrMessageLimit) {
			t.Errorf("parallel message: %v", err)
		}
	}
	if got := list(3); accepted != 3 || len(got) != 1 || len(got[0].GetMessage()) != 3 {
		t.Fatalf("accepted %d parallel messages, stored %v", accepted, got)
	}

	remove := &manager.DeleteMessageRequest{UserId: 2, Id: threads[0].GetId()}
	if _, err := server.DeleteMessage(ctx, remove); !errors.Is(err, faults.ErrMessageNotFound) {
		t.Fatalf("other user's delete: %v", err)
	}
	remove.UserId = 1
	if _, err := server.DeleteMessage(ctx, remove); err != nil {
		t.Fatal(err)
	}
	if got := list(1); len(got) != 1 || got[0].GetEmail() != "other@example.com" {
		t.Fatalf("after delete: %v", got)
	}
}

func TestUserDetails(t *testing.T) {
	admin, service := setup(t)
	server := user.NewServer(service)
	ctx := context.Background()

	details := func() *manager.GetUserDetailsResponse {
		t.Helper()
		res, err := server.GetUserDetails(ctx, &manager.SimpleRequest{UserId: 1})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if got := details(); got.GetAbout() != "" || got.GetUpdatedAt() != nil {
		t.Fatalf("new user: %v", got)
	}

	edit := &manager.EditUserDetailsRequest{UserId: 1, About: "First", CoverImage: "https://example.com/a.png"}
	if _, err := server.EditUserDetails(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `update portfolio.user set chatModel = 'vendor/model' where id = 1`); err != nil {
		t.Fatal(err)
	}
	edit.About, edit.ChatModel = "Second", "vendor/model"
	if _, err := server.EditUserDetails(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if got := details(); got.GetAbout() != "Second" || got.GetChatModel() != "vendor/model" {
		t.Fatalf("edited user: %v", got)
	}
	expectCounts(t, admin, map[string]int{"user": 1})
}

func TestPurgeUser(t *testing.T) {
	admin, service := setup(t)
	server := portfolio.NewServer(service)
	users := user.NewServer(service)
	data := userdata.NewServer(service)
	ctx := context.Background()

	for _, userID := range []int32{1, 2} {
		technology := addTechnology(t, server, userID, "Go")
		project := addProject(t, server, userID, "Platform", technology)
		if _, err := server.CreateExperience(ctx, &manager.ExperienceCreateRequest{
			UserId: userID, Company: "Company", Technologies: []int32{technology},
			Positions: []*manager.PositionCreate{{Role: "Engineer", Start: "2024-01", WorkDone: "Work", Projects: []int32{project}}},
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := server.AddMessage(ctx, &manager.AddMessageRequest{UserId: userID, Name: "Visitor", Email: "a@example.com", Message: "Hi"}); err != nil {
			t.Fatal(err)
		}
		if _, err := users.EditUserDetails(ctx, &manager.EditUserDetailsRequest{UserId: userID, About: "About", CoverImage: "https://example.com/a.png"}); err != nil {
			t.Fatal(err)
		}
	}
	addTechnology(t, server, 7, "Only a technology")

	userIDs := func() []int32 {
		t.Helper()
		res, err := data.ListUserIds(ctx, &manager.ListUserIdsRequest{UserId: 1})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetUserIds()
	}
	if got := userIDs(); !slices.Equal(got, []int32{1, 2, 7}) {
		t.Fatalf("user ids %v", got)
	}

	for range 2 {
		if _, err := data.PurgeUser(ctx, &manager.PurgeUserRequest{UserId: 1, TargetUserId: 2}); err != nil {
			t.Fatal(err)
		}
	}
	if got := userIDs(); !slices.Equal(got, []int32{1, 7}) {
		t.Fatalf("user ids after purge %v", got)
	}
	expectCounts(t, admin, map[string]int{
		"user": 1, "message": 1, "technology": 2, "project": 1, "experience": 1, "position": 1,
		"technology_project": 1, "technology_experience": 1, "project_position": 1,
	})
	if got := listExperiences(t, server, 1); len(got) != 1 || len(got[0].GetPositions()[0].GetProjects()) != 1 || len(got[0].GetTechnologies()) != 1 {
		t.Fatalf("user 1 lost data: %v", got)
	}
}
