package region

import (
	"strconv"
	"strings"
)

// Dev commands: chat lines starting with "::" from dev players, when Config.DevCommands is on
// (cmd/world -dev-commands). They're aids for trying features locally before the features that drive
// them exist, never staff tools: a saved character (a real join ticket) can't use them, whatever the
// setting, and dev players are never saved, so nothing they do lasts. A command line isn't chat:
// nobody hears it. Unknown or malformed commands do nothing.
//
//	::xp <skill id|all> <amount>   grant XP (e.g. "::xp lumberjacking 500")

// devCommand runs a dev command line (without its "::"). It reports whether the line was one.
func (r *Region) devCommand(e *entity, text []rune) bool {
	if !r.cfg.DevCommands || e.character != "" || len(text) < 2 || text[0] != ':' || text[1] != ':' {
		return false
	}
	args := strings.Fields(string(text[2:]))
	if len(args) == 3 && args[0] == "xp" {
		amount, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || amount < 1 {
			return true
		}
		if args[1] == "all" {
			for i := range r.cfg.Skills.Len() {
				r.grantXP(e, i, amount)
			}
		} else if i, ok := r.cfg.Skills.Index(args[1]); ok {
			r.grantXP(e, i, amount)
		}
	}
	return true
}
