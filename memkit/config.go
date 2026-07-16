package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/zephos-zero/go-boost/errs"
	"github.com/zephos-zero/go-boost/render"
)

// Environment variable names for the location flags. Kept beside the flag
// wiring so the nudge and the resolver agree on the exact spelling.
const (
	envStore = "MEMKIT_STORE"
	envPack  = "MEMKIT_PACK"
)

// resolvedConfig is the outcome of applying flag › env › file › default
// precedence to the CLI's location and output settings. Resolution lives in the
// binary; the core library is handed already-resolved paths.
type resolvedConfig struct {
	store  resolvedLocation
	pack   resolvedLocation
	format render.Format
}

// resolve gathers each precedence tier explicitly — rather than letting a
// merged view collapse them — because the store-arg nudge must know whether the
// store path came from the argument specifically, not from env or config. Viper
// is used only to read the config file.
func (a *app) resolve(cmd *cobra.Command) (resolvedConfig, error) {
	format, err := render.ParseFormat(a.output)
	if err != nil {
		return resolvedConfig{}, err
	}

	fileStore, filePack, err := a.readConfigFile()
	if err != nil {
		return resolvedConfig{}, err
	}

	store, err := resolveStore(candidates{
		arg:    argValue(cmd, "store", a.store),
		env:    os.Getenv(envStore),
		config: fileStore,
	})
	if err != nil {
		return resolvedConfig{}, err
	}

	pack := resolvePack(candidates{
		arg:    argValue(cmd, "pack", a.pack),
		env:    os.Getenv(envPack),
		config: filePack,
	})

	// §2b: nudge only when --store was passed as an argument (not env/config),
	// and only once per invocation (this runs in PersistentPreRunE).
	if store.source == sourceArg {
		// Best-effort hint; a failed stderr write must not fail the command.
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
			"tip: set %s=%s to avoid passing --store on every command\n", envStore, store.path)
	}

	return resolvedConfig{store: store, pack: pack, format: format}, nil
}

// argValue returns val only when the named flag was explicitly set on the
// command line, so an unset flag never masquerades as an argument-tier value.
func argValue(cmd *cobra.Command, name, val string) string {
	if cmd.Flags().Changed(name) {
		return val
	}
	return ""
}

// readConfigFile loads the store and pack settings from the config file when
// one is given via --config. A missing file is not an error; a malformed one
// is. Automatic discovery of memkit.yaml in the XDG config dir and the store
// dir arrives with the store lifecycle in M2.
func (a *app) readConfigFile() (store, pack string, err error) {
	if a.cfgFile == "" {
		// TODO(M2): discover memkit.yaml in the XDG config dir and the store dir.
		return "", "", nil
	}
	v := viper.New()
	v.SetConfigFile(a.cfgFile)
	if err := v.ReadInConfig(); err != nil {
		return "", "", errs.Wrapf(errs.Invalid, err, "read config file %q", a.cfgFile)
	}
	return v.GetString("store"), v.GetString("pack"), nil
}
