package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

func TestCreateProjectRequestAcceptsANameOfLowercaseLettersDigitsAndDashes(t *testing.T) {
	t.Parallel()

	for description, input := range map[string]string{
		"one letter":        "a",
		"letters":           "payments",
		"digit at the end":  "team1",
		"dash inside":       "team-1",
		"two dashes inside": "team--1",
		"63 characters":     strings.Repeat("a", 63),
	} {
		t.Run(fmt.Sprintf("%s %+q", description, input), func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateProjectRequest{Name: input})

			// assert
			assert.NoError(t, err)
		})
	}
}

func TestCreateProjectRequestRefusesEveryOtherName(t *testing.T) {
	t.Parallel()

	for description, input := range map[string]string{
		"empty":               "",
		"uppercase letter":    "Payments",
		"digit at the start":  "1team",
		"dash at the start":   "-team",
		"dash at the end":     "team-",
		"underscore":          "team_1",
		"space inside":        "team 1",
		"space at the start":  " team",
		"newline at the end":  "team\n",
		"letter with umlaut":  "päyments",
		"Cyrillic lookalike":  "p\u0430yments",
		"zero-width space":    "payments\u200b",
		"NUL":                 "pay\x00ments",
		"escape sequence":     "pay\x1b[2Jments",
		"64 characters":       strings.Repeat("a", 64),
		"64 with a dash":      "a" + strings.Repeat("-", 62) + "a",
		"only a dash":         "-",
		"dot between letters": "team.one",
	} {
		t.Run(fmt.Sprintf("%s %+q", description, input), func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateProjectRequest{Name: input})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "must start with a lowercase letter")
		})
	}
}

func TestCreateProjectRefusesACallWithoutALoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	service := NewProjectService(nil)
	request := connect.NewRequest(&authorityv1.CreateProjectRequest{Name: "payments"})

	// act
	_, err := service.CreateProject(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestCreateProjectCreatesTheProjectForTheUserOfTheLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	ctx := signedInContext(t)
	loginSession, err := loginSessionFromContext(ctx)
	require.NoError(t, err)

	projects := &fakeProjects{created: &model.Project{ID: model.ProjectID{1}, Name: "payments"}}
	service := NewProjectService(projects)
	request := connect.NewRequest(&authorityv1.CreateProjectRequest{Name: "payments"})

	// act
	_, err = service.CreateProject(ctx, request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, loginSession.UserID, projects.creatorUserID)
}

func TestCreateProjectReturnsTheProjectThatWasCreated(t *testing.T) {
	t.Parallel()

	// arrange
	created := &model.Project{ID: model.ProjectID{1}, Name: "the-stored-name"}
	service := NewProjectService(&fakeProjects{created: created})
	request := connect.NewRequest(&authorityv1.CreateProjectRequest{Name: "payments"})

	// act
	response, err := service.CreateProject(signedInContext(t), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, created.ID.String(), response.Msg.GetId())
	assert.Equal(t, "the-stored-name", response.Msg.GetName())
}

type fakeProjects struct {
	created       *model.Project
	creatorUserID model.UserID
}

func (f *fakeProjects) Create(_ context.Context, creatorUserID model.UserID, _ string) (*model.Project, error) {
	f.creatorUserID = creatorUserID

	return f.created, nil
}

func (*fakeProjects) List(context.Context) ([]*model.Project, error) {
	return nil, nil
}
