// Package prompt asks the questions sos init puts to a person at a terminal.
// Each question goes to stderr, so stdout stays for results, and is read from
// stdin.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// input reads stdin for every question. A reader per question would keep
// whatever it buffered past its own line, and the next question would lose it.
var input = bufio.NewReader(os.Stdin)

// ErrNoAnswer is a question stdin could not answer, because it ended or could
// not be read. Asking again would read nothing again, so a caller stops.
var ErrNoAnswer = errors.New("no answer")

// Terminal reports whether stdin is a terminal, the only time sos asks.
func Terminal() bool {
	// Ask the terminal driver, since /dev/null is a character device too and would pass a mode check.
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// Ask prints question, with def in brackets when there is one, and returns
// the answer without surrounding spaces, or def when the answer is blank. End
// of input is an error wrapping ErrNoAnswer, never an empty answer.
func Ask(question, def string) (string, error) {
	// Keep asking while a blank answer has no default to stand for it.
	for {
		label := question + ": "
		if def != "" {
			label = question + " [" + def + "]: "
		}

		fmt.Fprint(os.Stderr, label)

		answer, err := readLine()

		if err != nil {
			return "", err
		}

		if answer != "" {
			return answer, nil
		}

		if def != "" {
			return def, nil
		}
	}
}

// Confirm asks a yes or no question and reports a yes. Anything but y or yes,
// in any case, is a no, a blank answer included: each yes sos asks for makes
// something public. End of input is an error wrapping ErrNoAnswer.
func Confirm(question string) (bool, error) {
	fmt.Fprint(os.Stderr, question+" [y/N] ")

	answer, err := readLine()

	if err != nil {
		return false, err
	}

	answer = strings.ToLower(answer)

	return answer == "y" || answer == "yes", nil
}

// readLine reads one line from stdin, without its line ending and surrounding
// spaces.
func readLine() (string, error) {
	line, err := input.ReadString('\n')

	// A line cut short by end of input is not an answer anyone confirmed with Enter.
	if err != nil {
		return "", fmt.Errorf("%w: stdin ended: %w", ErrNoAnswer, err)
	}

	// TrimSpace also drops the \r a Windows terminal sends before \n.
	return strings.TrimSpace(line), nil
}
