package config

// Keys for `orb go`.
const (
	KeyGoRoot = "go.root"
	KeyGoJSON = "go.json"
)

const goOwner = "app.golang"

var (
	GoRootKey = KeyDef{
		Key:      KeyGoRoot,
		FlagName: "root",
		Description: "The directory the default Go is installed in; when not given, the one Go's installers use: " +
			`/usr/local/go, or C:\Program Files\Go on Windows`,
		Default: "",
		Owner:   goOwner,
	}
	GoJSONKey = KeyDef{
		Key:         KeyGoJSON,
		FlagName:    "json",
		Description: "Print the installed versions as JSON",
		Default:     false,
		Owner:       goOwner,
	}
)

func goKeys() []KeyDef {
	return []KeyDef{GoRootKey, GoJSONKey}
}
