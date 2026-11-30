package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// ctrl+n / ctrl+p move the selection like down / up; they don't close the palette.
func TestPaletteCtrlNP(t *testing.T) {
	p := &Palette{rows: []paletteRow{{header: "Actions"}, {action: &paletteAction{}}, {action: &paletteAction{}}}, sel: 1}
	if done, _, _ := p.Update(tea.KeyMsg{Type: tea.KeyCtrlN}); done || p.sel != 2 {
		t.Fatalf("ctrl+n: done=%v sel=%d, want false 2", done, p.sel)
	}
	if done, _, _ := p.Update(tea.KeyMsg{Type: tea.KeyCtrlP}); done || p.sel != 1 {
		t.Fatalf("ctrl+p: done=%v sel=%d, want false 1", done, p.sel)
	}
	if done, _, _ := p.Update(tea.KeyMsg{Type: tea.KeyEsc}); !done {
		t.Fatal("esc should close the palette")
	}
}

// The command center stays inside the window at every height, even when its
// list fills the space it's allowed.
func TestPaletteFitsWindow(t *testing.T) {
	rows := []paletteRow{{header: "Actions"}}
	for range 60 {
		rows = append(rows, paletteRow{action: &paletteAction{"x", "Do something", "x"}})
	}
	for h := 12; h <= 80; h++ {
		p := &Palette{rows: rows, sel: 1, input: textinput.New()}
		p.SetSize(120, h)
		screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 120)+"\n", h), "\n")
		out := p.Overlay(Model{}, screen)
		if n := strings.Count(out, "\n") + 1; n != h || !strings.Contains(out, "╰") {
			t.Fatalf("height %d: %d lines, bottom border shown: %v", h, n, strings.Contains(out, "╰"))
		}
	}
}

func TestTitleSafe(t *testing.T) {
	if got := titleSafe("fix\x1b]2;pwned\x07 bug\n", 80); got != "fix]2;pwned bug" {
		t.Fatalf("control characters kept: %q", got)
	}
	long := titleSafe(strings.Repeat("é", 100), 80)
	if n := len([]rune(long)); n != 81 {
		t.Fatalf("length %d, want 80 + ellipsis", n)
	}
}

// Keys reach a floating pane's program as the bytes a real terminal would send.
func TestPaneKeySeq(t *testing.T) {
	cases := []struct {
		k    tea.KeyMsg
		want string
	}{
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("é")}, "é"},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true}, "\x1bx"},
		{tea.KeyMsg{Type: tea.KeyCtrlX}, "\x18"},
		{tea.KeyMsg{Type: tea.KeyEsc}, "\x1b"},
		{tea.KeyMsg{Type: tea.KeyBackspace}, "\x7f"},
		{tea.KeyMsg{Type: tea.KeyShiftTab}, "\x1b[Z"},
		{tea.KeyMsg{Type: tea.KeyCtrlLeft}, "\x1b[1;5D"},
		{tea.KeyMsg{Type: tea.KeyCtrlShiftUp}, "\x1b[1;6A"},
		{tea.KeyMsg{Type: tea.KeyShiftEnd}, "\x1b[1;2F"},
		{tea.KeyMsg{Type: tea.KeyCtrlPgDown}, "\x1b[6;5~"},
	}
	for _, c := range cases {
		if seq, _, ok := paneKeySeq(c.k); !ok || seq != c.want {
			t.Errorf("%s: got %q (ok=%v), want %q", c.k, seq, ok, c.want)
		}
	}
	// plain cursor keys are left to the emulator, which knows the cursor-key mode
	if _, code, ok := paneKeySeq(tea.KeyMsg{Type: tea.KeyUp}); ok || code == 0 {
		t.Errorf("up: ok=%v code=%d, want the key code", ok, code)
	}
}

func TestActiveSlash(t *testing.T) {
	cases := []struct {
		text  string
		start int
		query string
		ok    bool
	}{
		{"/rev", 0, "rev", true},
		{"/", 0, "", true},
		{"fix it /sk", 7, "sk", true},
		{"a/b", 0, "", false},         // not after a space
		{"/review now", 0, "", false}, // the cursor is past the command
		{"say \"/x", 0, "", false},    // quoted
	}
	for _, c := range cases {
		line := []rune(c.text)
		start, query, ok := activeSlash(line, len(line))
		if ok != c.ok || (ok && (start != c.start || query != c.query)) {
			t.Errorf("%q: got (%d, %q, %v), want (%d, %q, %v)", c.text, start, query, ok, c.start, c.query, c.ok)
		}
	}
	cmds := []slashCommand{{Name: "review"}, {Name: "skill:preview", Kind: "skill"}, {Name: "rev"}}
	got := rankCommands(cmds, "rev", false)
	if len(got) != 3 || got[0].Name != "rev" || got[1].Name != "review" {
		t.Errorf("ranking: %+v", got)
	}
	if got := rankCommands(cmds, "", true); len(got) != 1 || got[0].Name != "skill:preview" {
		t.Errorf("inline lists only skills: %+v", got)
	}
}

// Answers go back keyed by header: a choice's label, a typed answer replacing it
// for single choice and joining the choices for multiple choice.
func TestQuestionAnswers(t *testing.T) {
	qs := parseQuestions(json.RawMessage(`{"questions":[
		{"question":"Pick a color","header":"Color","options":[{"label":"Red"},{"label":"Green"}],"allowOther":true},
		{"question":"Toppings?","header":"Toppings","multiSelect":true,"options":[{"label":"Cheese"},{"label":"Ham"}],"allowOther":true},
		{"question":"Anything else?","header":"Note","options":[],"allowEmpty":true}]}`))
	if len(qs) != 3 {
		t.Fatalf("parsed %d questions", len(qs))
	}
	m := Model{perms: map[string][]PermissionReq{}}
	mm, _ := m.openQuestion("a", PermissionReq{ID: "r"}, qs)
	f := mm.(Model).question
	f.picked[0][1] = true
	f.picked[1][0], f.picked[1][1] = true, true
	f.text[1].SetValue("Pineapple")
	got := f.answers()
	want := map[string]string{"Color": "Green", "Toppings": "Cheese, Ham, Pineapple", "Note": ""}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
	if parseQuestions(json.RawMessage(`{"questions":[{"question":"x"}]}`)) != nil {
		t.Error("a question without header and options should not parse")
	}
}

// /clear and /exit (and their aliases) are recognised only as a whole message,
// listed after the agent's own commands, and win over an agent command of the same name.
func TestClientCommands(t *testing.T) {
	for text, want := range map[string]string{"/clear": "clear", " /new ": "clear", "/q": "exit", "/quit": "exit",
		"/clear now": "", "please /clear": "", "/clearly": "", "clear": ""} {
		got := ""
		if c := clientCommand(text); c != nil {
			got = c.Name
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
	list := withClientCommands([]slashCommand{{Name: "clear", Kind: "command"}, {Name: "review"}})
	if len(list) != 3 || list[0].Name != "review" || list[1].Kind != "client" {
		t.Errorf("merged list: %+v", list)
	}
	if got := rankCommands(list, "qui", false); len(got) != 1 || got[0].Name != "exit" {
		t.Errorf("alias match: %+v", got)
	}
}

// An Oh My Pi multiple-choice round ("(1 selected) …" with "Other" and "Done
// selecting") reads as one checkbox question with an own-answer field.
func TestQuestionBoxListsOptions(t *testing.T) {
	in := json.RawMessage(`{"questions":[{"question":"(1 selected) Pick colors","header":"Response","options":[
		{"label":"Red"},{"label":"Green"},{"label":"Blue"},{"label":"Other (type your own)"},{"label":"[+] Done selecting"}]}]}`)
	meta := json.RawMessage(`{"extensionUiMethod":"select","answerHeader":"Response"}`)
	m := Model{perms: map[string][]PermissionReq{"a": {{ID: "r", Kind: "question", Input: in, Metadata: meta}}}}
	_, qs, _ := m.pendingQuestion("a")
	if q := qs[0]; !q.MultiSelect || !q.AllowOther || len(q.Options) != 3 || q.Question != "Pick colors" || q.omp.done != "[+] Done selecting" {
		t.Fatalf("round read as %+v", q)
	}
	box := ansi.Strip(m.permBox(Agent{ID: "a"}, 100))
	for _, want := range []string{"Pick colors", "☐ Red", "☐ Blue", "Other: your own answer"} {
		if !strings.Contains(box, want) {
			t.Errorf("box lacks %q:\n%s", want, box)
		}
	}
	if strings.Contains(box, "Done selecting") || strings.Contains(box, "(1 selected)") {
		t.Errorf("box shows omp's round mechanics:\n%s", box)
	}
}

// An answered Oh My Pi multiple choice is sent round by round: each pick, then
// "Other" and its text, then "Done selecting"; a round of another question is left alone.
func TestAskPlanRounds(t *testing.T) {
	meta := func(method string) json.RawMessage { return json.RawMessage(`{"extensionUiMethod":"` + method + `"}`) }
	round := func(id, method, title string) PermissionReq {
		in := `{"questions":[{"question":"` + title + `","header":"Response","options":[]}]}`
		return PermissionReq{ID: id, Kind: "question", Title: title, Input: json.RawMessage(in), Metadata: meta(method)}
	}
	plan := &askPlan{title: "Pick colors", picks: []string{"Red", "Blue"}, custom: "purple", done: "[+] Done selecting", answered: map[string]bool{}}
	m := Model{perms: map[string][]PermissionReq{}, askPlans: map[string]*askPlan{"a": plan}}
	steps := []struct {
		req   PermissionReq
		check func() bool
	}{
		{round("1", "select", "Pick colors"), func() bool { return len(plan.picks) == 1 }},
		{round("2", "select", "(1 selected) Pick colors"), func() bool { return len(plan.picks) == 0 && !plan.customSent }},
		{round("3", "select", "(2 selected) Pick colors"), func() bool { return plan.customSent && plan.custom == "purple" }},
		{round("4", "input", "Pick colors"), func() bool { return plan.custom == "" && !plan.finished }},
		{round("5", "select", "(3 selected) Pick colors"), func() bool { return plan.finished }},
	}
	for i, s := range steps {
		m.perms["a"] = []PermissionReq{s.req}
		if m.driveAsk("a") == nil || !s.check() {
			t.Fatalf("round %d (%s %q) not answered as planned: %+v", i+1, s.req.Metadata, s.req.Title, plan)
		}
		if m.driveAsk("a") != nil {
			t.Fatalf("round %d answered twice", i+1)
		}
	}
	other := &askPlan{title: "Pick colors", picks: []string{"Red"}, answered: map[string]bool{}}
	m.askPlans["a"] = other
	m.perms["a"] = []PermissionReq{round("9", "select", "Something else")}
	if m.driveAsk("a") != nil || m.askPlans["a"] != nil {
		t.Fatal("a different question was answered from the plan")
	}
}

// Oh My Pi's ask (19.x) titles each round "Header\n\n(N selected) Question": the
// count after the header must not end the answering. A required multiple choice
// asks its first round without "Done selecting"; when it comes back for more,
// the form shows what's checked already, and only changes are sent.
func TestAskMultiRoundsWithHeader(t *testing.T) {
	meta := json.RawMessage(`{"extensionUiMethod":"select"}`)
	round := func(id, title string, done bool) PermissionReq {
		opts := `{"label":"Apple"},{"label":"Banana"},{"label":"Cherry"},{"label":"Other (type your own)"}`
		if done {
			opts += `,{"label":"[+] Done selecting"}`
		}
		in := `{"questions":[{"question":` + strconv.Quote(title) + `,"header":"Response","options":[` + opts + `]}]}`
		return PermissionReq{ID: id, Kind: "question", Title: title, Input: json.RawMessage(in), Metadata: meta}
	}
	const q = "Fruits\n\nPick the fruits you like"
	const q1 = "Fruits\n\n(1 selected) Pick the fruits you like"
	const q2 = "Fruits\n\n(2 selected) Pick the fruits you like"
	sent := func(m *Model, req PermissionReq) bool {
		m.perms["a"] = []PermissionReq{req}
		return m.driveAsk("a") != nil
	}

	// an optional multiple choice: both picks, then Done, all from one form
	m := &Model{perms: map[string][]PermissionReq{}, askPlans: map[string]*askPlan{}}
	m.perms["a"] = []PermissionReq{round("1", q, true)}
	_, qs, _ := m.pendingQuestion("a")
	mm, _ := m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	m.question.picked[0] = map[int]bool{0: true, 2: true}
	if m.submitQuestion() == nil {
		t.Fatal("first round not answered")
	}
	plan := m.askPlans["a"]
	if !sent(m, round("2", q1, true)) || !sent(m, round("3", q2, true)) || !plan.finished {
		t.Fatalf("rounds after the header's count not answered: %+v", plan)
	}

	// a required one: its first round looks like a single choice
	m = &Model{perms: map[string][]PermissionReq{}, askPlans: map[string]*askPlan{}}
	m.perms["a"] = []PermissionReq{round("1", q, false)}
	_, qs, _ = m.pendingQuestion("a")
	mm, _ = m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	m.question.picked[0] = map[int]bool{0: true} // Apple
	m.submitQuestion()
	m.perms["a"] = []PermissionReq{round("2", q1, true)}
	_, qs, _ = m.pendingQuestion("a")
	mm, _ = m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	if !m.question.picked[0][0] || len(m.question.picked[0]) != 1 {
		t.Fatalf("the question came back without Apple checked: %v", m.question.picked[0])
	}
	m.question.picked[0][1] = true // add Banana
	m.submitQuestion()
	plan = m.askPlans["a"]
	if len(plan.picks) != 0 || len(plan.sent) != 1 || plan.sent[0] != "Banana" {
		t.Fatalf("sent %v (left %v), want only Banana: Apple is checked already", plan.sent, plan.picks)
	}
	if !sent(m, round("3", q2, true)) || !plan.finished {
		t.Fatalf("Done selecting not sent: %+v", plan)
	}

	// an optional one can be sent with nothing checked: straight to Done selecting
	m = &Model{perms: map[string][]PermissionReq{}, askPlans: map[string]*askPlan{}}
	m.perms["a"] = []PermissionReq{round("1", q, true)}
	_, qs, _ = m.pendingQuestion("a")
	mm, _ = m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	if m.submitQuestion() == nil || m.question != nil {
		t.Fatalf("an optional multiple choice with nothing checked wasn't sent: %v", m.question.err)
	}
	if plan = m.askPlans["a"]; !plan.finished || len(plan.sent) != 0 {
		t.Fatalf("nothing checked should answer Done selecting at once: %+v", plan)
	}

	// paseo-tui restarted mid-question: "(3 selected)" of three options means all are
	// checked, so the form shows them checked and unchecking one sends that one
	m = &Model{perms: map[string][]PermissionReq{}, askPlans: map[string]*askPlan{}}
	m.perms["a"] = []PermissionReq{round("1", "Fruits\n\n(3 selected) Pick the fruits you like", true)}
	_, qs, _ = m.pendingQuestion("a")
	mm, _ = m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	if len(m.question.picked[0]) != 3 {
		t.Fatalf("all three should show checked: %v", m.question.picked[0])
	}
	delete(m.question.picked[0], 1) // uncheck Banana
	m.submitQuestion()
	if plan = m.askPlans["a"]; len(plan.sent) != 1 || plan.sent[0] != "Banana" {
		t.Fatalf("sent %v, want only Banana switched off", plan.sent)
	}
	// fewer checked than options, and no memory of which: the form says so
	m.perms["a"] = []PermissionReq{round("2", "Fruits\n\n(1 selected) Pick the fruits you like", true)}
	_, qs, _ = m.pendingQuestion("a")
	mm, _ = m.openQuestion("a", m.perms["a"][0], qs)
	*m = mm.(Model)
	if len(m.question.picked[0]) != 0 || !strings.Contains(m.question.note, "1 already checked") {
		t.Fatalf("unknown checks: picked %v, note %q", m.question.picked[0], m.question.note)
	}
}

// A default provider, model and thinking level from the settings wins over the
// New workspace form's remembered choice; without one, the remembered choice stays.
func TestNewAgentDefaults(t *testing.T) {
	c := defaultConfig()
	m := Model{prefs: c, state: &uiState{NewProvider: "codex", NewModel: "gpt-6", NewThinking: "high"}}
	mm, _ := m.openNewFormMode(false, "")
	if f := mm.(Model).form; f.provider != "codex" || f.model != "gpt-6" || f.thinking != "high" {
		t.Fatalf("no default: got %s %s %s, want the remembered codex gpt-6 high", f.provider, f.model, f.thinking)
	}
	c.NewAgents.Provider, c.NewAgents.Model, c.NewAgents.Thinking = "claude", "claude-sonnet-5", "low"
	mm, _ = m.openNewFormMode(false, "")
	if f := mm.(Model).form; f.provider != "claude" || f.model != "claude-sonnet-5" || f.thinking != "low" {
		t.Fatalf("default: got %s %s %s, want claude claude-sonnet-5 low", f.provider, f.model, f.thinking)
	}
}
