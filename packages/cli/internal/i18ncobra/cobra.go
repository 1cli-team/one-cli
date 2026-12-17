// Package i18ncobra connects Cobra commands and pflag sets to one-core's
// locale catalog without coupling one-core to Cobra.
package i18ncobra

import (
	"errors"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

const (
	// AnnotationShort is the cobra command annotation key under
	// which we store the i18n message key for cmd.Short. RefreshTree
	// uses it to re-resolve translations after locale changes.
	AnnotationShort = "one.i18n.short"
	AnnotationLong  = "one.i18n.long"
	AnnotationFlag  = "one.i18n.flag"
)

// MarkShort records the i18n key for cmd.Short and immediately
// applies the translation. After locale changes (Init), call
// RefreshTree(root) so cmd.Short picks up the new locale.
func MarkShort(cmd *cobra.Command, key string) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[AnnotationShort] = key
	cmd.Short = i18n.T(key)
}

// MarkLong is the Long counterpart to MarkShort.
func MarkLong(cmd *cobra.Command, key string) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[AnnotationLong] = key
	cmd.Long = i18n.T(key)
}

// MarkFlagUsage stores a catalogue key on one local flag and refreshes its
// help text immediately. It is safe to call after StringVar/BoolVar and before
// the command is mounted on the root.
func MarkFlagUsage(cmd *cobra.Command, name, key string) {
	if cmd == nil {
		return
	}
	flag := cmd.Flags().Lookup(name)
	if flag == nil {
		flag = cmd.PersistentFlags().Lookup(name)
	}
	if flag == nil {
		return
	}
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[AnnotationFlag] = []string{key}
	flag.Usage = i18n.T(key)
}

func refreshFlagSet(set *pflag.FlagSet) {
	if set == nil {
		return
	}
	set.VisitAll(func(flag *pflag.Flag) {
		if keys := flag.Annotations[AnnotationFlag]; len(keys) > 0 {
			flag.Usage = i18n.T(keys[0])
		}
	})
}

// RefreshTree re-evaluates every annotated Short/Long/Flag under root in the
// active locale.
func RefreshTree(root *cobra.Command) {
	if root == nil {
		return
	}
	if key, ok := root.Annotations[AnnotationShort]; ok {
		root.Short = i18n.T(key)
	}
	if key, ok := root.Annotations[AnnotationLong]; ok {
		root.Long = i18n.T(key)
	}
	refreshFlagSet(root.LocalNonPersistentFlags())
	refreshFlagSet(root.PersistentFlags())
	refreshFlagSet(root.InheritedFlags())
	for _, child := range root.Commands() {
		RefreshTree(child)
	}
}

// Argument validators keep CLI syntax stable and translate only diagnostics.
func NoArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return i18n.Errorf("args.none", cmd.CommandPath())
	}
	return nil
}

func ExactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return i18n.Errorf("args.exact", cmd.CommandPath(), n, len(args))
		}
		return nil
	}
}

func MaximumNArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) > n {
			return i18n.Errorf("args.maximum", cmd.CommandPath(), n, len(args))
		}
		return nil
	}
}

func MinimumNArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < n {
			return i18n.Errorf("args.minimum", cmd.CommandPath(), n, len(args))
		}
		return nil
	}
}

func RangeArgs(minimum, maximum int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := MinimumNArgs(minimum)(cmd, args); err != nil {
			return err
		}
		return MaximumNArgs(maximum)(cmd, args)
	}
}

// FlagError uses pflag's typed errors so user input is never translated or
// mistaken for a message template. Unknown dependency errors pass through.
func FlagError(_ *cobra.Command, err error) error {
	var unknown *pflag.NotExistError
	var missing *pflag.ValueRequiredError
	var invalid *pflag.InvalidValueError
	var syntax *pflag.InvalidSyntaxError
	switch {
	case errors.As(err, &unknown):
		return i18n.Errorf("flag.unknown", unknown.GetSpecifiedName())
	case errors.As(err, &missing):
		return i18n.Errorf("flag.value_required", missing.GetFlag().Name)
	case errors.As(err, &invalid):
		return i18n.Errorf("flag.value_invalid", invalid.GetFlag().Name, invalid.GetValue(), invalid.GetFlag().Value.Type())
	case errors.As(err, &syntax):
		return i18n.Errorf("flag.syntax", syntax.GetSpecifiedFlag())
	default:
		return err
	}
}
