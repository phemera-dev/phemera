package connections_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/cli/internal/connections"
	"github.com/phemera-dev/phemera/internal/secret"
)

const (
	productionServer = "https://phemera.example"
	stagingServer    = "https://staging.example/phemera/"
	scriptServer     = "https://script.example"
	newServer        = "https://new.example"

	noFile = ""

	onlyProductionFile = `{
		"connections": {
			"production": {"server": "https://phemera.example", "token": "production token"}
		}
	}`

	threeConnectionsFile = `{
		"connections": {
			"production": {"server": "https://phemera.example", "token": "production token"},
			"staging": {"server": "https://staging.example/phemera/", "token": "staging token"},
			"admin": {"server": "https://phemera.example", "token": "admin token"}
		}
	}`
)

// savedConnectionsPath returns where the store keeps its file.
func savedConnectionsPath(t *testing.T) string {
	t.Helper()

	configDirectory, err := os.UserConfigDir()
	require.NoError(t, err)

	return filepath.Join(configDirectory, "phemera", "connections.json")
}

// newStore returns a store whose file is in a new, empty configuration
// directory and holds fileText. With noFile, there is no file. The PHEMERA_
// variables that the store reads are empty.
func newStore(t *testing.T, fileText string) connections.Store {
	t.Helper()

	configDirectory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDirectory)
	// macOS takes the configuration directory from HOME.
	t.Setenv("HOME", configDirectory)
	// Windows takes the configuration directory from AppData.
	t.Setenv("AppData", configDirectory)
	t.Setenv("PHEMERA_CONNECTION", "")
	t.Setenv("PHEMERA_SERVER", "")
	t.Setenv("PHEMERA_TOKEN", "")

	if fileText != noFile {
		path := savedConnectionsPath(t)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(fileText), 0o600))
	}

	return connections.NewStore()
}

func TestCurrentIsTheConnectionNamedByTheFlag(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	current, err := store.Current("admin")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "admin", current.Name)
	assert.Equal(t, productionServer, current.AuthorityURL)
	assert.Equal(t, "admin token", current.Token.Reveal())
}

func TestCurrentIsTheConnectionNamedByTheVariableWhenThereIsNoFlag(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "staging")

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", current.Name)
	assert.Equal(t, stagingServer, current.AuthorityURL)
	assert.Equal(t, "staging token", current.Token.Reveal())
}

func TestCurrentPrefersTheFlagOverTheVariable(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "staging")

	// act
	current, err := store.Current("admin")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "admin", current.Name)
}

func TestCurrentIsTheOnlySavedConnectionWhenNoNameIsGiven(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "production", current.Name)
	assert.Equal(t, productionServer, current.AuthorityURL)
	assert.Equal(t, "production token", current.Token.Reveal())
}

func TestCurrentHasNoTokenForAConnectionThatIsSignedOut(t *testing.T) {
	// arrange
	store := newStore(t, `{"connections": {"production": {"server": "https://phemera.example"}}}`)

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "production", current.Name)
	assert.Empty(t, current.Token.Reveal())
}

func TestCurrentFailsWhenSeveralAreSavedAndNoNameIsGiven(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.Current("")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"admin", "production", "staging"`)
	assert.Contains(t, err.Error(), "--connection")
	assert.Contains(t, err.Error(), "PHEMERA_CONNECTION")
}

func TestCurrentSaysToRunLoginWhenNothingIsSaved(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.Current("")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Run `phemera login <url>`")
}

func TestCurrentFailsForANameThatIsNotSavedAndListsTheSavedNames(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.Current("testing")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no saved connection named "testing"`)
	assert.Contains(t, err.Error(), `"admin", "production", "staging"`)
}

func TestCurrentSaysHowToSaveANameWhenNothingIsSaved(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.Current("testing")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no saved connection named "testing"`)
	assert.Contains(t, err.Error(), `phemera login <url> --connection "testing"`)
}

func TestCurrentQuotesSavedNamesThatATerminalWouldInterpret(t *testing.T) {
	// arrange
	store := newStore(t, `{"connections": {"a\u001b[31m": {"server": "https://phemera.example"}}}`)

	// act
	_, err := store.Current("testing")

	// assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "\x1b")
}

func TestCurrentNamesTheFileThatIsNotValid(t *testing.T) {
	// arrange
	store := newStore(t, "not json")

	// act
	_, err := store.Current("")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), savedConnectionsPath(t))
}

func TestCurrentIsMadeFromTheServerAndTheTokenVariables(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	t.Setenv("PHEMERA_SERVER", scriptServer)
	t.Setenv("PHEMERA_TOKEN", "script token")

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Empty(t, current.Name)
	assert.Equal(t, scriptServer, current.AuthorityURL)
	assert.Equal(t, "script token", current.Token.Reveal())
}

func TestCurrentFromTheServerVariableAloneHasNoToken(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	t.Setenv("PHEMERA_SERVER", productionServer)

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Empty(t, current.Name)
	assert.Equal(t, productionServer, current.AuthorityURL)
	assert.Empty(t, current.Token.Reveal())
}

func TestCurrentFromTheVariablesIgnoresTheConnectionVariable(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "staging")
	t.Setenv("PHEMERA_SERVER", scriptServer)
	t.Setenv("PHEMERA_TOKEN", "script token")

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Empty(t, current.Name)
	assert.Equal(t, scriptServer, current.AuthorityURL)
}

func TestCurrentFromTheVariablesDoesNotReadTheFile(t *testing.T) {
	// arrange
	store := newStore(t, "not json")
	t.Setenv("PHEMERA_SERVER", scriptServer)
	t.Setenv("PHEMERA_TOKEN", "script token")

	// act
	current, err := store.Current("")

	// assert
	require.NoError(t, err)
	assert.Equal(t, scriptServer, current.AuthorityURL)
}

func TestCurrentFailsForATokenVariableWithoutAServerVariable(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	t.Setenv("PHEMERA_TOKEN", "script token")

	// act
	_, err := store.Current("")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PHEMERA_SERVER isn't")
}

func TestCurrentFailsForTheFlagNextToTheServerOrTheTokenVariable(t *testing.T) {
	for _, variable := range []string{"PHEMERA_SERVER", "PHEMERA_TOKEN"} {
		t.Run(variable, func(t *testing.T) {
			// arrange
			store := newStore(t, threeConnectionsFile)
			t.Setenv(variable, "set")

			// act
			_, err := store.Current("admin")

			// assert
			require.Error(t, err)
			assert.Contains(t, err.Error(), "not both")
		})
	}
}

func TestForLoginWithAURLAndAFlagIsSavedUnderTheNameFromTheFlag(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	forLogin, err := store.ForLogin(newServer, "new")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "new", forLogin.Name)
	assert.Equal(t, newServer, forLogin.AuthorityURL)
	assert.Empty(t, forLogin.Token.Reveal())
}

func TestForLoginWithAURLAndNoFlagIsSavedUnderTheURL(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	forLogin, err := store.ForLogin(newServer, "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, newServer, forLogin.Name)
	assert.Equal(t, newServer, forLogin.AuthorityURL)
}

func TestForLoginWithAURLDoesNotTakeTheNameFromTheConnectionVariable(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "production")

	// act
	forLogin, err := store.ForLogin(newServer, "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, newServer, forLogin.Name)
	assert.Equal(t, newServer, forLogin.AuthorityURL)
}

func TestForLoginWithASavedURLAndANewFlagNameIsASecondConnectionToThatServer(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	forLogin, err := store.ForLogin(productionServer, "third")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "third", forLogin.Name)
	assert.Equal(t, productionServer, forLogin.AuthorityURL)
}

func TestForLoginWithAFlagNameThatIsSavedForTheSameURLIsThatConnection(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	forLogin, err := store.ForLogin(stagingServer, "staging")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", forLogin.Name)
	assert.Equal(t, stagingServer, forLogin.AuthorityURL)
	assert.Empty(t, forLogin.Token.Reveal())
}

func TestForLoginFailsForAFlagNameThatIsSavedForAnotherURL(t *testing.T) {
	for _, url := range []string{newServer, productionServer + "/"} {
		t.Run(url, func(t *testing.T) {
			// arrange
			store := newStore(t, threeConnectionsFile)

			// act
			_, err := store.ForLogin(url, "production")

			// assert
			require.Error(t, err)
			assert.Contains(t, err.Error(), productionServer)
			assert.Contains(t, err.Error(), "phemera connections remove")
		})
	}
}

func TestForLoginQuotesASavedServerThatATerminalWouldInterpret(t *testing.T) {
	// arrange
	store := newStore(t, `{"connections": {"production": {"server": "https://a\u001b[31m.example"}}}`)

	// act
	_, err := store.ForLogin(newServer, "production")

	// assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "\x1b")
}

func TestForLoginWithAURLThatOneConnectionHasIsThatConnection(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	forLogin, err := store.ForLogin(stagingServer, "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", forLogin.Name)
	assert.Equal(t, stagingServer, forLogin.AuthorityURL)
}

func TestForLoginFailsForAURLThatSeveralConnectionsHave(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.ForLogin(productionServer, "")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"admin", "production"`)
	assert.NotContains(t, err.Error(), "staging")
	assert.Contains(t, err.Error(), "--connection")
}

func TestForLoginFailsForAURLThatIsTheNameOfAConnectionToAnotherServer(t *testing.T) {
	// arrange
	store := newStore(t, `{"connections": {"https://new.example": {"server": "https://phemera.example"}}}`)

	// act
	_, err := store.ForLogin(newServer, "")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "phemera connections remove")
}

func TestForLoginWithoutAURLIsTheConnectionNamedByTheFlagWithoutItsToken(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "admin")

	// act
	forLogin, err := store.ForLogin("", "staging")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", forLogin.Name)
	assert.Equal(t, stagingServer, forLogin.AuthorityURL)
	assert.Empty(t, forLogin.Token.Reveal())
}

func TestForLoginWithoutAURLIsTheConnectionNamedByTheVariable(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	t.Setenv("PHEMERA_CONNECTION", "staging")

	// act
	forLogin, err := store.ForLogin("", "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", forLogin.Name)
	assert.Equal(t, stagingServer, forLogin.AuthorityURL)
}

func TestForLoginWithoutAURLIsTheOnlySavedConnection(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	forLogin, err := store.ForLogin("", "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "production", forLogin.Name)
	assert.Equal(t, productionServer, forLogin.AuthorityURL)
	assert.Empty(t, forLogin.Token.Reveal())
}

func TestForLoginWithoutAURLDoesNotUseTheServerAndTheTokenVariables(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	t.Setenv("PHEMERA_SERVER", scriptServer)
	t.Setenv("PHEMERA_TOKEN", "script token")

	// act
	forLogin, err := store.ForLogin("", "")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "production", forLogin.Name)
	assert.Equal(t, productionServer, forLogin.AuthorityURL)
}

func TestForLoginWithoutAURLFailsWhenSeveralAreSavedAndNoNameIsGiven(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.ForLogin("", "")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"admin", "production", "staging"`)
}

func TestForLoginWithoutAURLSaysToGiveOneWhenNothingIsSaved(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.ForLogin("", "")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), "phemera login <url>")
}

func TestForLoginWithoutAURLFailsForANameThatIsNotSaved(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.ForLogin("", "testing")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no saved connection named "testing"`)
}

func TestForLoginNamesTheFileThatIsNotValid(t *testing.T) {
	// arrange
	store := newStore(t, "not json")

	// act
	_, err := store.ForLogin(newServer, "")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), savedConnectionsPath(t))
}

func TestSaveStoresANewConnectionThatCurrentThenReturns(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.Save(connections.Connection{Name: "new", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)

	current, err := store.Current("new")
	require.NoError(t, err)
	assert.Equal(t, "new", current.Name)
	assert.Equal(t, newServer, current.AuthorityURL)
	assert.Equal(t, "new token", current.Token.Reveal())
}

func TestSaveReturnsNoConnectionForANameThatWasNotSaved(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	replaced, err := store.Save(connections.Connection{Name: "new", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)
	assert.Empty(t, replaced.Name)
	assert.Empty(t, replaced.AuthorityURL)
	assert.Empty(t, replaced.Token.Reveal())
}

func TestSaveReturnsTheConnectionThatWasSavedUnderTheNameBefore(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	replaced, err := store.Save(connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)
	assert.Equal(t, "production", replaced.Name)
	assert.Equal(t, productionServer, replaced.AuthorityURL)
	assert.Equal(t, "production token", replaced.Token.Reveal())
}

func TestSaveReplacesTheTokenOfASavedConnection(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	_, err := store.Save(connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)

	current, err := store.Current("production")
	require.NoError(t, err)
	assert.Equal(t, "new token", current.Token.Reveal())
}

func TestSaveFailsForANameThatIsSavedForAnotherServerAndKeepsTheSavedConnection(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	_, err := store.Save(connections.Connection{Name: "production", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.Error(t, err)

	current, err := store.Current("production")
	require.NoError(t, err)
	assert.Equal(t, productionServer, current.AuthorityURL)
	assert.Equal(t, "production token", current.Token.Reveal())
}

func TestSaveKeepsTheOtherConnections(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.Save(connections.Connection{Name: "new", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)

	staging, err := store.Current("staging")
	require.NoError(t, err)
	assert.Equal(t, stagingServer, staging.AuthorityURL)
	assert.Equal(t, "staging token", staging.Token.Reveal())
}

func TestSaveWritesTheFileWithTheConnectionsByName(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)

	// act
	_, err := store.Save(connections.Connection{Name: "new", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)

	fileText, err := os.ReadFile(savedConnectionsPath(t))
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"connections": {
			"new": {"server": "https://new.example", "token": "new token"},
			"production": {"server": "https://phemera.example", "token": "production token"}
		}
	}`, string(fileText))
}

func TestSignOutRemovesTheTokenAndKeepsTheConnection(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	production := connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("production token")}

	// act
	err := store.SignOut(production)

	// assert
	require.NoError(t, err)

	current, err := store.Current("production")
	require.NoError(t, err)
	assert.Equal(t, productionServer, current.AuthorityURL)
	assert.Empty(t, current.Token.Reveal())
}

func TestSignOutLeavesNoTokenFieldInTheFile(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	production := connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("production token")}

	// act
	err := store.SignOut(production)

	// assert
	require.NoError(t, err)

	fileText, err := os.ReadFile(savedConnectionsPath(t))
	require.NoError(t, err)
	assert.JSONEq(t, `{"connections": {"production": {"server": "https://phemera.example"}}}`, string(fileText))
}

func TestSignOutKeepsATokenThatIsNotTheGivenOne(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	signedInEarlier := connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("an older token")}

	// act
	err := store.SignOut(signedInEarlier)

	// assert
	require.NoError(t, err)

	current, err := store.Current("production")
	require.NoError(t, err)
	assert.Equal(t, "production token", current.Token.Reveal())
}

func TestSignOutKeepsTheTokensOfTheOtherConnections(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)
	production := connections.Connection{Name: "production", AuthorityURL: productionServer, Token: secret.New("production token")}

	// act
	err := store.SignOut(production)

	// assert
	require.NoError(t, err)

	admin, err := store.Current("admin")
	require.NoError(t, err)
	assert.Equal(t, "admin token", admin.Token.Reveal())
}

func TestSignOutChangesNothingForAConnectionThatIsNotSaved(t *testing.T) {
	// arrange
	store := newStore(t, onlyProductionFile)
	notSaved := connections.Connection{Name: "staging", AuthorityURL: stagingServer, Token: secret.New("production token")}

	// act
	err := store.SignOut(notSaved)

	// assert
	require.NoError(t, err)

	fileText, err := os.ReadFile(savedConnectionsPath(t))
	require.NoError(t, err)
	assert.JSONEq(t, onlyProductionFile, string(fileText))
}

func TestListReturnsAllConnectionsSortedByName(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	saved, err := store.List()

	// assert
	require.NoError(t, err)
	require.Len(t, saved, 3)
	assert.Equal(t, "admin", saved[0].Name)
	assert.Equal(t, productionServer, saved[0].AuthorityURL)
	assert.Equal(t, "admin token", saved[0].Token.Reveal())
	assert.Equal(t, "production", saved[1].Name)
	assert.Equal(t, "staging", saved[2].Name)
	assert.Equal(t, stagingServer, saved[2].AuthorityURL)
}

func TestListReturnsNoConnectionsWhenNothingIsSaved(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	saved, err := store.List()

	// assert
	require.NoError(t, err)
	assert.Empty(t, saved)
}

func TestListNamesTheFileThatIsNotValid(t *testing.T) {
	// arrange
	store := newStore(t, "not json")

	// act
	_, err := store.List()

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), savedConnectionsPath(t))
}

func TestRemoveReturnsTheConnectionItDeleted(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	removed, err := store.Remove("staging")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "staging", removed.Name)
	assert.Equal(t, stagingServer, removed.AuthorityURL)
	assert.Equal(t, "staging token", removed.Token.Reveal())
}

func TestRemoveDeletesTheConnectionAndKeepsTheOthers(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.Remove("staging")

	// assert
	require.NoError(t, err)

	saved, err := store.List()
	require.NoError(t, err)
	require.Len(t, saved, 2)
	assert.Equal(t, "admin", saved[0].Name)
	assert.Equal(t, "production", saved[1].Name)
}

func TestRemoveFailsForANameThatIsNotSavedAndListsTheSavedNames(t *testing.T) {
	// arrange
	store := newStore(t, threeConnectionsFile)

	// act
	_, err := store.Remove("testing")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no saved connection named "testing"`)
	assert.Contains(t, err.Error(), `"admin", "production", "staging"`)
}

func TestRemoveDoesNotSayToRunLoginWhenNothingIsSaved(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.Remove("testing")

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no saved connection named "testing"`)
	assert.NotContains(t, err.Error(), "phemera login")
}

func TestListNeverSeesAHalfWrittenFile(t *testing.T) {
	// arrange
	const saveCount = 100

	store := newStore(t, noFile)
	longToken := secret.New(strings.Repeat("t", 4096))

	var saveErr error

	savingDone := make(chan struct{})

	go func() {
		defer close(savingDone)

		for saveNumber := range saveCount {
			_, err := store.Save(connections.Connection{Name: strconv.Itoa(saveNumber), AuthorityURL: newServer, Token: longToken})
			saveErr = errors.Join(saveErr, err)
		}
	}()

	// act
	var listErr error

	for stillSaving := true; stillSaving && listErr == nil; {
		select {
		case <-savingDone:
			stillSaving = false
		default:
			_, listErr = store.List()
		}
	}

	<-savingDone

	// assert
	require.NoError(t, saveErr)
	require.NoError(t, listErr)
}

func TestSaveKeepsEveryConnectionWhenManySaveAtOnce(t *testing.T) {
	// arrange
	const saveCount = 50

	store := newStore(t, noFile)

	var (
		saves    sync.WaitGroup
		saveErrs = make(chan error, saveCount)
	)

	// act
	for saveNumber := range saveCount {
		saves.Go(func() {
			_, err := store.Save(connections.Connection{Name: strconv.Itoa(saveNumber), AuthorityURL: newServer})
			saveErrs <- err
		})
	}

	saves.Wait()
	close(saveErrs)

	// assert
	for err := range saveErrs {
		require.NoError(t, err)
	}

	saved, err := store.List()
	require.NoError(t, err)
	assert.Len(t, saved, saveCount)
}

func TestSaveLeavesOnlyTheFileAndItsLockBehind(t *testing.T) {
	// arrange
	store := newStore(t, noFile)

	// act
	_, err := store.Save(connections.Connection{Name: "new", AuthorityURL: newServer, Token: secret.New("new token")})

	// assert
	require.NoError(t, err)

	filesInDirectory, err := os.ReadDir(filepath.Dir(savedConnectionsPath(t)))
	require.NoError(t, err)
	require.Len(t, filesInDirectory, 2)
	assert.Equal(t, "connections.json", filesInDirectory[0].Name())
	assert.Equal(t, "connections.json.lock", filesInDirectory[1].Name())
}
