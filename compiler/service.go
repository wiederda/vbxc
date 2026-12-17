package compiler

import (
	"fmt"
	"strings"

	"vbxc/ast"
	"vbxc/host"
)

// Timer-Prüfungen für Dienstprogramme (VBXD).
//
// Die Laufzeit kann Timer nur anhand ihres Namens verwalten. Fehlerhafte
// Definitionen sollen deshalb bereits beim Bauen auffallen und nicht erst,
// wenn der Dienst läuft. Geprüft werden:
//
//   - Jeder timer.Start- und timer.StartDaily-Aufruf besitzt einen Timer-Namen.
//   - Timer-Namen sind innerhalb eines Dienstes eindeutig; Groß- und
//     Kleinschreibung wird dabei nicht unterschieden.
//   - Jeder in OnStart gestartete Timer wird in OnStop gestoppt.
//   - OnStop stoppt keinen Timer, der nicht in OnStart gestartet wurde.
//   - timer.StopAll() in OnStop gilt als vollständige Bereinigung.
//   - Timer-Namen sind Zeichenketten-Literale. Dynamische Namen lassen sich
//     nicht statisch prüfen und werden deshalb abgelehnt.
//   - Die Uhrzeit von timer.StartDaily ist ein Literal im Format HH:MM.

type timerScope uint8

const (
	timerScopeTop timerScope = iota
	timerScopeOnStart
	timerScopeOnStop
	timerScopeProc
)

type timerCall struct {
	name string
	key  string
	loc  ast.Loc
}

type timerValidator struct {
	err error

	startsByKey map[string]timerCall
	starts      []timerCall // alle Starts in Quellreihenfolge

	onStartByKey map[string]timerCall
	onStart      []timerCall

	stopsByKey map[string]timerCall
	stops      []timerCall

	stopAllOnStop bool
}

// ValidateServiceTimers prüft die Timer-Regeln eines Dienstprogramms. Der
// Aufrufer stellt sicher, dass die Anweisungen im Service-Modus gebaut werden.
// Bei einem Verstoß wird ein *Error mit Quelldatei und Zeile zurückgegeben.
func ValidateServiceTimers(stmts []ast.Stmt) error {
	v := &timerValidator{
		startsByKey:  make(map[string]timerCall),
		onStartByKey: make(map[string]timerCall),
		stopsByKey:   make(map[string]timerCall),
	}
	v.walkStmts(stmts, timerScopeTop)
	if v.err != nil {
		return v.err
	}

	// Ein Stop in OnStop muss zu einem Start in OnStart gehören.
	for _, stop := range v.stops {
		if _, ok := v.onStartByKey[stop.key]; !ok {
			return timerError(stop.loc, "Timer '%s' wird in OnStop gestoppt, aber in OnStart nicht gestartet.", stop.name)
		}
	}

	// Ohne StopAll muss jeder in OnStart gestartete Timer einzeln gestoppt
	// werden. StopAll in OnStop bereinigt dagegen alle Timer.
	if !v.stopAllOnStop {
		for _, start := range v.onStart {
			if _, ok := v.stopsByKey[start.key]; !ok {
				return timerError(start.loc, "Timer '%s' wird in OnStart gestartet, in OnStop aber nicht gestoppt. Dort muss timer.Stop(\"%s\") oder timer.StopAll() stehen.", start.name, start.name)
			}
		}
	}
	return nil
}

func timerError(loc ast.Loc, format string, args ...any) error {
	return &Error{File: loc.File, Line: loc.Line, Msg: fmt.Sprintf(format, args...)}
}

func timerScopeForProc(name string) timerScope {
	switch {
	case strings.EqualFold(name, "OnStart"):
		return timerScopeOnStart
	case strings.EqualFold(name, "OnStop"):
		return timerScopeOnStop
	default:
		return timerScopeProc
	}
}

func timerKey(name string) string { return strings.ToLower(name) }

func (v *timerValidator) addStart(loc ast.Loc, name string, scope timerScope) {
	key := timerKey(name)
	if first, ok := v.startsByKey[key]; ok {
		v.err = timerError(loc, "Timer '%s' wird mehrfach gestartet (zuerst in %s). Timer-Namen müssen innerhalb eines Dienstes eindeutig sein; Groß-/Kleinschreibung wird nicht unterschieden.", name, timerLocation(first.loc))
		return
	}
	call := timerCall{name: name, key: key, loc: loc}
	v.startsByKey[key] = call
	v.starts = append(v.starts, call)
	if scope == timerScopeOnStart {
		v.onStartByKey[key] = call
		v.onStart = append(v.onStart, call)
	}
}

func (v *timerValidator) addStop(loc ast.Loc, name string, scope timerScope) {
	if scope != timerScopeOnStop {
		return
	}
	key := timerKey(name)
	call := timerCall{name: name, key: key, loc: loc}
	if _, ok := v.stopsByKey[key]; !ok {
		v.stopsByKey[key] = call
	}
	v.stops = append(v.stops, call)
}

func timerLocation(loc ast.Loc) string {
	switch {
	case loc.File != "" && loc.Line > 0:
		return fmt.Sprintf("%s: Zeile %d", loc.File, loc.Line)
	case loc.Line > 0:
		return fmt.Sprintf("Zeile %d", loc.Line)
	default:
		return "unbekannter Stelle"
	}
}

func (v *timerValidator) timerName(loc ast.Loc, call string, args []ast.Expr) (string, bool) {
	if len(args) == 0 {
		v.err = timerError(loc, "%s: Timer-Name fehlt.", call)
		return "", false
	}
	literal, ok := args[0].(*ast.StringNode)
	if !ok {
		v.err = timerError(loc, "%s: Timer-Name muss ein Zeichenketten-Literal sein. Dynamische Namen lassen sich nicht auf Eindeutigkeit und Start/Stop-Zuordnung prüfen.", call)
		return "", false
	}
	return literal.Value, true
}

// checkDailyTime prüft die Uhrzeit eines täglichen Timers. Wie der Name muss
// sie ein Literal sein, damit Tippfehler beim Bauen auffallen.
func (v *timerValidator) checkDailyTime(loc ast.Loc, call string, args []ast.Expr) {
	if v.err != nil {
		return
	}
	if len(args) < 2 {
		v.err = timerError(loc, "%s: Uhrzeit fehlt (erwartet: \"HH:MM\").", call)
		return
	}
	literal, ok := args[1].(*ast.StringNode)
	if !ok {
		v.err = timerError(loc, "%s: Uhrzeit muss ein Zeichenketten-Literal im Format \"HH:MM\" sein.", call)
		return
	}
	if _, _, err := host.ParseDailyTime(literal.Value); err != nil {
		v.err = timerError(loc, "%s: %v.", call, err)
	}
}

func (v *timerValidator) checkCall(loc ast.Loc, name string, args []ast.Expr, scope timerScope) {
	switch {
	case strings.EqualFold(name, "timer.Start"), strings.EqualFold(name, "timer.StartDaily"):
		timerName, ok := v.timerName(loc, name, args)
		if ok {
			v.addStart(loc, timerName, scope)
		}
		if strings.EqualFold(name, "timer.StartDaily") {
			v.checkDailyTime(loc, name, args)
		}
	case strings.EqualFold(name, "timer.Stop"):
		timerName, ok := v.timerName(loc, name, args)
		if ok {
			v.addStop(loc, timerName, scope)
		}
	case strings.EqualFold(name, "timer.StopAll"):
		if scope == timerScopeOnStop {
			v.stopAllOnStop = true
		}
	}
}

func (v *timerValidator) walkStmts(stmts []ast.Stmt, scope timerScope) {
	for _, stmt := range stmts {
		if v.err != nil {
			return
		}
		v.walkStmt(stmt, scope)
	}
}

func (v *timerValidator) walkStmt(stmt ast.Stmt, scope timerScope) {
	if stmt == nil || v.err != nil {
		return
	}
	switch n := stmt.(type) {
	case *ast.AssignNode:
		v.walkExpr(n.Value, scope)
	case *ast.CompoundAssignNode:
		v.walkExpr(n.Left, scope)
		v.walkExpr(n.Right, scope)
	case *ast.ArrayAssignNode:
		v.walkExpr(n.Value, scope)
		v.walkExpr(n.Index, scope)
		v.walkExpr(n.Index2, scope)
	case *ast.DimArrayNode:
		v.walkExpr(n.Size1, scope)
		v.walkExpr(n.Size2, scope)
	case *ast.PublicNode:
		v.walkExpr(n.Value, scope)
	case *ast.PublicArrayNode:
		v.walkExpr(n.Size1, scope)
		v.walkExpr(n.Size2, scope)
	case *ast.PrintNode:
		v.walkExpr(n.Value, scope)
		v.walkExpr(n.Color, scope)
	case *ast.IfNode:
		for _, branch := range n.Branches {
			v.walkExpr(branch.Cond, scope)
			v.walkStmts(branch.Body, scope)
		}
		v.walkStmts(n.Else, scope)
	case *ast.SelectNode:
		v.walkExpr(n.Expression, scope)
		for _, branch := range n.Cases {
			for _, cond := range branch.Conditions {
				v.walkExpr(cond, scope)
			}
			v.walkStmts(branch.Body, scope)
		}
		v.walkStmts(n.Default, scope)
	case *ast.ForNode:
		v.walkExpr(n.Start, scope)
		v.walkExpr(n.End, scope)
		v.walkStmts(n.Body, scope)
	case *ast.ForEachNode:
		v.walkExpr(n.Iterable, scope)
		v.walkStmts(n.Body, scope)
	case *ast.WhileNode:
		v.walkExpr(n.Condition, scope)
		v.walkStmts(n.Body, scope)
	case *ast.DoLoopNode:
		v.walkExpr(n.Condition, scope)
		v.walkStmts(n.Body, scope)
	case *ast.SubNode:
		v.walkStmts(n.Body, timerScopeForProc(n.Name))
	case *ast.FuncNode:
		v.walkStmts(n.Body, timerScopeForProc(n.Name))
	case *ast.CallNode:
		v.checkCall(n.Loc, n.Name, n.Args, scope)
		for _, arg := range n.Args {
			v.walkExpr(arg, scope)
		}
	case *ast.ReturnNode:
		v.walkExpr(n.Value, scope)
	case *ast.TryNode:
		v.walkStmts(n.TryBody, scope)
		v.walkStmts(n.CatchBody, scope)
		v.walkStmts(n.FinallyBody, scope)
	case *ast.MultiStmtNode:
		v.walkStmts(n.Stmts, scope)
	}
}

func (v *timerValidator) walkExpr(expr ast.Expr, scope timerScope) {
	if expr == nil || v.err != nil {
		return
	}
	switch n := expr.(type) {
	case *ast.CallExprNode:
		v.checkCall(n.Loc, n.Name, n.Args, scope)
		for _, arg := range n.Args {
			v.walkExpr(arg, scope)
		}
	case *ast.UnaryOpNode:
		v.walkExpr(n.Right, scope)
	case *ast.BinOpNode:
		v.walkExpr(n.Left, scope)
		v.walkExpr(n.Right, scope)
	case *ast.MapIndexNode:
		v.walkExpr(n.Base, scope)
		v.walkExpr(n.Key, scope)
	case *ast.ArrayLiteralNode:
		for _, element := range n.Elements {
			v.walkExpr(element, scope)
		}
	case *ast.RangeNode:
		v.walkExpr(n.Low, scope)
		v.walkExpr(n.High, scope)
	case *ast.IsNode:
		v.walkExpr(n.Value, scope)
	}
}
