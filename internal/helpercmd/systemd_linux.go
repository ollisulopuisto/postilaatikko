//go:build linux

package helpercmd

import "strings"

// unitLockdown has only directives that a user service can apply without extra
// privileges. Directives for files (ProtectSystem and others) are left out on
// purpose: systemd accepts them here and then does nothing on many systems.
// The helper limits its own file access when it starts; see lockdown.go.
const unitLockdown = "UMask=0077\nNoNewPrivileges=yes\nLockPersonality=yes\nRestrictRealtime=yes\nRestrictSUIDSGID=yes\nRestrictNamespaces=yes\nSystemCallArchitectures=native\n"

// renderSystemdUnit renders a user unit without invoking a shell. args must
// contain the serve subcommand and its flags, as in the launchd ProgramArguments.
// Both systemd specifiers (%) and environment expansion ($) are disabled for
// literal user-supplied paths and arguments.
func renderSystemdUnit(binary string, args []string) string {
	var unit strings.Builder
	unit.WriteString("[Unit]\nDescription=Postilaatikko helper\n\n[Service]\nType=simple\nExecStart=")
	unit.WriteString(quoteSystemdArg(binary))
	for _, arg := range args {
		unit.WriteByte(' ')
		unit.WriteString(quoteSystemdArg(arg))
	}
	unit.WriteString("\nRestart=on-failure\nRestartSec=5\n" + unitLockdown + "\n[Install]\nWantedBy=default.target\n")
	return unit.String()
}

func quoteSystemdArg(arg string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, char := range arg {
		switch char {
		case '\\':
			quoted.WriteString(`\\`)
		case '"':
			quoted.WriteString(`\"`)
		case '%':
			quoted.WriteString("%%")
		case '$':
			quoted.WriteString("$$")
		case '\n':
			quoted.WriteString(`\n`)
		case '\r':
			quoted.WriteString(`\r`)
		case '\t':
			quoted.WriteString(`\t`)
		default:
			if char < 0x20 || char == 0x7f {
				const hex = "0123456789abcdef"
				quoted.WriteString(`\x`)
				quoted.WriteByte(hex[byte(char)>>4])
				quoted.WriteByte(hex[byte(char)&15])
			} else {
				quoted.WriteRune(char)
			}
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}
