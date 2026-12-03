package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bbsnly/sdlc/internal/model"
)

type storyRow struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Priority  *int     `json:"priority,omitempty"`
	BlockedBy []string `json:"blocked_by,omitempty"`
	Next      bool     `json:"next,omitempty"`
	// HeldBy is the checkout holding the story, where the repository has
	// more than one.
	HeldBy string `json:"held_by,omitempty"`
	// heldIn is HeldBy as a person reads it.
	heldIn string
	// waiting is BlockedBy as a person reads it, with the reason a dependency
	// will never be done. --json keeps the ids a script can look up.
	waiting []string
}

type storyListPayload struct {
	OK      bool       `json:"ok"`
	Stories []storyRow `json:"stories"`
}

func newStoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "story",
		Short:   "Work with the backlog",
		Example: "  sdlc story list\n  sdlc story show US-001",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newStoryListCmd(), newStoryShowCmd())
	return cmd
}

type storyShowPayload struct {
	OK    bool            `json:"ok"`
	Story json.RawMessage `json:"story"`
}

func newStoryShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   verbShow + " ID",
		Short: "Print one story as the backlog holds it",
		Long: "show prints the story with this id as the backlog holds it: every key, in the\n" +
			"file's order and spelling, the ones sdlc has no name for included, so that\n" +
			"reading one story does not take reading the whole backlog.\n\n" +
			"With --json it is under story, with ok beside it.",
		Example: "  sdlc story show US-001\n  sdlc story show US-001 --json",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, _, err := openStore(cmd)
			if err != nil {
				return err
			}
			story, err := s.StoryAsHeld(args[0])
			if err != nil {
				return err
			}
			if wantJSON(cmd) {
				return emitJSON(cmd.OutOrStdout(), storyShowPayload{OK: true, Story: story})
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s\n", story)
			return nil
		},
	}
}

func newStoryListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   verbList,
		Short: "List the backlog, and say what is holding each story back",
		Long: "list shows every story with its status and priority, marks the one that\n" +
			"`sdlc start` would pick, and names the unfinished dependencies of any story\n" +
			"that cannot start yet.",
		Example: "  sdlc story list\n  sdlc story list --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, _, err := openStore(cmd)
			if err != nil {
				return err
			}
			backlog, err := s.Backlog()
			if err != nil {
				return err
			}

			holders, shown := holdersShown(s)
			nextID := ""
			if sel, ok := pickable(backlog, holders).Next(); ok {
				nextID = sel.Story.ID
			}

			rows := make([]storyRow, 0, len(backlog.Stories))
			blockedBy := backlog.Blocked()
			for i := range backlog.Stories {
				story := &backlog.Stories[i]
				blocked := blockedBy(story)
				rows = append(rows, storyRow{
					ID:        story.ID,
					Title:     story.Title,
					Status:    string(story.Status),
					Priority:  story.Priority,
					BlockedBy: blocked,
					waiting:   backlog.WaitingFor(blocked),
					Next:      story.ID == nextID,
				})
				if h, ok := holders[story.ID]; ok && shown {
					rows[i].HeldBy, rows[i].heldIn = h.Checkout, heldIn(story.ID, h)
				}
			}

			if wantJSON(cmd) {
				return emitJSON(cmd.OutOrStdout(), storyListPayload{OK: true, Stories: rows})
			}
			printStories(cmd, backlog, s.Config().Backlog.Path, rows, elsewhere(backlog, holders))
			return nil
		},
	}
}

func printStories(cmd *cobra.Command, backlog *model.Backlog, path string, rows []storyRow, held []string) {
	w := cmd.OutOrStdout()
	if len(rows) == 0 {
		fmt.Fprint(w, "The backlog is empty.\n\n"+writeAStory(path))
		return
	}

	idWidth, statusWidth := 0, 0
	for _, r := range rows {
		idWidth = max(idWidth, len(r.ID))
		statusWidth = max(statusWidth, len(r.Status))
	}

	for _, r := range rows {
		marker := "  "
		if r.Next {
			marker = "> "
		}
		priority := " -"
		if r.Priority != nil {
			priority = fmt.Sprintf("%2s", strconv.Itoa(*r.Priority))
		}
		line := fmt.Sprintf("%s%-*s  %-*s  %s  %s",
			marker, idWidth, r.ID, statusWidth, r.Status, priority, oneLine(r.Title))
		if len(r.waiting) > 0 {
			line += "  (waiting on " + strings.Join(r.waiting, ", ") + ")"
		}
		if r.heldIn != "" {
			line += "  (" + r.heldIn + ")"
		}
		fmt.Fprintln(w, line)
	}

	for _, r := range rows {
		if r.Next {
			fmt.Fprintf(w, "\n> is what `sdlc start` would pick.\n")
			return
		}
	}
	// The table above already shows every status, so this says why without the
	// fault framing that "nothing is runnable" carries into a finished backlog.
	said, _ := nothingToStartSaid(backlog, held)
	fmt.Fprint(w, said)
}
