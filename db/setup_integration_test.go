//go:build integration

package db_test

import (
	"context"
	"net/url"
	"os"
	"testing"

	"manager/controller/portfolio"
	"manager/db"

	"github.com/Aditya-0011/common/contracts/go/manager"
	"github.com/jackc/pgx/v5/pgxpool"
)

var scripts = []string{"master", "user", "message", "technology", "project", "experience"}

func setup(t *testing.T) (admin, service *pgxpool.Pool) {
	t.Helper()
	address := os.Getenv("MANAGER_TEST_POSTGRES_URL")
	if address == "" {
		t.Skip("MANAGER_TEST_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	if _, err := admin.Exec(ctx, `drop schema if exists portfolio cascade`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		for _, name := range scripts {
			script, err := os.ReadFile("../sql/" + name + ".sql")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := admin.Exec(ctx, string(script)); err != nil {
				t.Fatalf("loading %s.sql: %v", name, err)
			}
		}
	}

	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("role", "manager_service")
	parsed.RawQuery = query.Encode()
	service, err = db.Connect(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	return admin, service
}

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `select count(*) from portfolio.`+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func expectCounts(t *testing.T, pool *pgxpool.Pool, want map[string]int) {
	t.Helper()
	for table, n := range want {
		if got := count(t, pool, table); got != n {
			t.Errorf("%s has %d rows, want %d", table, got, n)
		}
	}
}

func addTechnology(t *testing.T, server manager.PortfolioServiceServer, userID int32, name string) int32 {
	t.Helper()
	ctx := context.Background()
	if _, err := server.CreateTechnology(ctx, &manager.TechnologyCreateRequest{
		UserId:           userID,
		Name:             name,
		ImageUrl:         "https://example.com/a.svg",
		FallbackImageUrl: "https://example.com/a.png",
		Category:         manager.TechnologyCategory_TECHNOLOGY_CATEGORY_LANGUAGE,
		Visibility:       manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_SHOWN,
	}); err != nil {
		t.Fatal(err)
	}
	for _, tech := range listTechnologies(t, server, userID) {
		if tech.GetName() == name {
			return tech.GetId()
		}
	}
	t.Fatalf("technology %q was not created", name)
	return 0
}

func listProjects(t *testing.T, server manager.PortfolioServiceServer, userID int32) []*manager.Project {
	t.Helper()
	res, err := server.GetProjects(context.Background(), &manager.SimpleRequest{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetProjects()
}

func addProject(t *testing.T, server manager.PortfolioServiceServer, userID int32, name string, technologies ...int32) int32 {
	t.Helper()
	if _, err := server.CreateProject(context.Background(), &manager.ProjectCreateRequest{
		UserId:       userID,
		Name:         name,
		Description:  "Description",
		ImageUrl:     "https://example.com/a.png",
		Technologies: technologies,
	}); err != nil {
		t.Fatal(err)
	}
	for _, project := range listProjects(t, server, userID) {
		if project.GetName() == name {
			return project.GetId()
		}
	}
	t.Fatalf("project %q was not created", name)
	return 0
}

func listExperiences(t *testing.T, server manager.PortfolioServiceServer, userID int32) []*manager.Experience {
	t.Helper()
	res, err := server.GetExperiences(context.Background(), &manager.SimpleRequest{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetExperiences()
}

func TestServiceRoleCannotWriteDirectly(t *testing.T) {
	_, service := setup(t)
	ctx := context.Background()
	server := portfolio.NewServer(service)
	tech := addTechnology(t, server, 1, "Go")
	project := addProject(t, server, 1, "Platform", tech)

	for _, statement := range []string{
		`insert into portfolio.user (id, about, coverImage) values (1, 'a', 'b')`,
		`insert into portfolio.message (userId, name, email, messages) values (1, 'a', 'b', array['c'])`,
		`insert into portfolio.experience (userId, company, start) values (1, 'a', '2024-01')`,
		`insert into portfolio.position (experienceId, role, start, workDone) values (1, 'a', '2024-01', 'b')`,
		`insert into portfolio.technology_experience (technologyId, experienceId) values (1, 1)`,
		`insert into portfolio.project_position (projectId, positionId) values (1, 1)`,
		`update portfolio.project set name = 'Hacked'`,
		`delete from portfolio.technology`,
		`delete from portfolio.technology_project`,
		`truncate portfolio.project`,
		`drop table portfolio.project`,
	} {
		if _, err := service.Exec(ctx, statement); sqlState(err) != "42501" {
			t.Errorf("%s: got %v, want permission denied", statement, err)
		}
	}
	if got := listProjects(t, server, 1); len(got) != 1 || got[0].GetId() != project || got[0].GetName() != "Platform" {
		t.Fatalf("project changed: %v", got)
	}
}
