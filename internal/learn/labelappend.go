package learn

import "fmt"

// AppendLabelV3 appends the rows of pairs (LEARNING.md section 7.3) and
// saves, so they are signed with the state: the entry of the pair writer
// (row 8 of section 16), as AppendLabel is LABEL-WRITER1's. Each row is one
// Line writes, of a lesson this ledger holds, with no secret-shaped word;
// one row that is not refuses them all, before anything is written. The
// rows move no tally and no tier (tallies). LabelRows holds them from now,
// and the index reads them as it does once the file is read again
// (indexLabels).
//
// The state is saved once, after the last row, and also when a later row
// could not be written (the file's cap), so no row this call wrote is left
// unsigned. The lock is held from the read of the state to that save; no
// rows is no write, and takes none.
func (l *Ledger) AppendLabelV3(rows ...LabelV3) error {
	if l.readOnly {
		return ErrReadOnly
	}
	if len(rows) == 0 {
		return nil
	}
	release, err := l.lock()
	if err != nil {
		return err
	}
	defer release()
	if err := l.current(); err != nil {
		return err
	}
	lines := make([][]byte, len(rows))
	for i, r := range rows {
		if l.index(r.LessonID) < 0 {
			return fmt.Errorf("learn: this ledger holds no lesson %q; no row was written", r.LessonID)
		}
		b, err := r.Line()
		if err != nil {
			return err
		}
		if err := screenWords(r.LessonID, r.SessionID, string(r.Label), r.Rule, r.Arm, r.Mode); err != nil {
			return err
		}
		lines[i] = b
	}
	checked := func([]byte) error { return nil }
	wrote, trimmed := 0, false
	var failed error
	for i, r := range rows {
		var cut bool
		if cut, failed = appendRow(l.root, l.project, FileLabels, lines[i], checked); failed != nil {
			break
		}
		trimmed = trimmed || cut
		if r.Given == nil {
			r.Given = []int64{}
		}
		l.rows = append(l.rows, r)
		l.labels.add(Label{LessonID: r.LessonID, SessionID: r.SessionID, AtUnixMS: r.AtUnixMS, Label: r.Label})
		wrote++
	}
	if wrote == 0 {
		return failed
	}
	if trimmed {
		// A row that did not fit dropped old ones, fires among them: what the
		// ledger holds of the file is read again before it is signed (HD6-6).
		if err := l.rereadLabels(); err != nil {
			return err
		}
	}
	if err := l.write(); err != nil {
		return err
	}
	return failed
}
