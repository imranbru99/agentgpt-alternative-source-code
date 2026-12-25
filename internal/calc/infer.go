package calc

import "strings"

// Type is what is known about an expression before anybody answers a question.
type Type struct {
	Kind Kind
	Dim  Dim
	Opts []string // the possible texts of a choice; empty when any text is possible
}

// Types gives the types of names to Infer.
type Types struct {
	Name   func(string) (Type, error)
	Parts  map[string]bool // parts that “shown” may name; nil forbids the function
	Tables map[string]*Table
}

func (t *Types) column(n *Node) (*Table, Type, error) {
	tab := t.Tables[n.Tab]
	if tab == nil {
		return nil, Type{}, Problem("There is no table “" + n.Tab + "”.")
	}
	i, ok := tab.Column(n.Name)
	if !ok {
		keys := []string{}
		for _, c := range tab.Cols {
			keys = append(keys, c.Key)
		}
		return nil, Type{}, Problem("The table “" + n.Tab + "” has no column “" + n.Name + "”. It has " + strings.Join(keys, ", ") + ".")
	}
	c := tab.Cols[i]
	out := Type{Kind: c.Kind}
	if c.Kind == Num {
		u, _ := ParseUnit(c.Unit)
		out.Dim = u.Dim
	}
	return tab, out, nil
}

// Infer checks an expression without values and returns its type. in names the table whose rows are being looked at.
func (t *Types) Infer(n *Node, in ...string) (Type, error) {
	args := make([]Type, len(n.Args))
	get := func(from int, tabs ...string) error {
		for i := from; i < len(n.Args); i++ {
			v, err := t.Infer(n.Args[i], append(append([]string{}, in...), tabs...)...)
			if err != nil {
				return err
			}
			args[i] = v
		}
		return nil
	}
	cond := func(i int) error {
		if args[i].Kind != Bool {
			return Problem("A condition is needed here, but there is " + args[i].Kind.String() + ".")
		}
		return nil
	}
	switch n.Op {
	case "num":
		return Type{Kind: Num, Dim: n.Val.Dim}, nil
	case "text":
		return Type{Kind: Text, Opts: []string{n.Val.Text}}, nil
	case "bool":
		return Type{Kind: Bool}, nil
	case "name":
		return t.Name(n.Name)
	case "col":
		_, c, err := t.column(n)
		if err != nil {
			return c, err
		}
		for _, x := range in {
			if x == n.Tab {
				return c, nil
			}
		}
		return c, Problem("“" + n.Tab + "." + n.Name + "” is a whole column. Use lookup, tier, sum, rows, lowest or highest to get one value.")
	case "call":
		return t.call(n, in, args, get, cond)
	}
	if err := get(0); err != nil {
		return Type{}, err
	}
	switch n.Op {
	case "and", "or", "not":
		for i := range args {
			if err := cond(i); err != nil {
				return Type{}, err
			}
		}
		return Type{Kind: Bool}, nil
	case "neg":
		if args[0].Kind != Num {
			return Type{}, Problem("Only a number can have a minus sign.")
		}
		return args[0], nil
	case "in", "=", "!=":
		for _, b := range args[1:] {
			if err := alike(args[0], b); err != nil {
				return Type{}, err
			}
		}
		return Type{Kind: Bool}, nil
	case "<", "<=", ">", ">=":
		if args[0].Kind != args[1].Kind || args[0].Kind != Num && args[0].Kind != Date {
			return Type{}, Problem("“" + n.Op + "” compares two numbers or two dates.")
		}
		if args[0].Dim != args[1].Dim {
			return Type{}, mixed("compare", args[0].Dim, args[1].Dim)
		}
		return Type{Kind: Bool}, nil
	}
	a, b := args[0], args[1]
	if a.Kind == Date && b.Kind == Num && b.Dim == "h" && (n.Op == "+" || n.Op == "-") {
		return a, nil
	}
	if a.Kind != Num || b.Kind != Num {
		k := a.Kind
		if k == Num {
			k = b.Kind
		}
		return Type{}, Problem("“" + n.Op + "” needs numbers, but one side is " + k.String() + ".")
	}
	switch n.Op {
	case "*":
		a.Dim = combine(a.Dim, b.Dim, 1)
	case "/":
		a.Dim = combine(a.Dim, b.Dim, -1)
	default:
		if a.Dim != b.Dim {
			return Type{}, mixed(map[string]string{"+": "add", "-": "subtract"}[n.Op], a.Dim, b.Dim)
		}
	}
	return a, nil
}

func alike(a, b Type) error {
	if a.Kind == Many && b.Kind == Text {
		return Problem("Use has(…) to ask whether several choices include one.")
	}
	if a.Kind != b.Kind {
		return Problem("Cannot compare " + a.Kind.String() + " with " + b.Kind.String() + ".")
	}
	if a.Kind == Num && a.Dim != b.Dim {
		return mixed("compare", a.Dim, b.Dim)
	}
	return known(a, b)
}

// known finds misspelled choices.
func known(a, b Type) error {
	if len(a.Opts) == 0 || len(b.Opts) == 0 {
		return nil
	}
	if len(b.Opts) > 1 && len(a.Opts) == 1 {
		a, b = b, a
	}
	for _, x := range a.Opts {
		for _, y := range b.Opts {
			if strings.EqualFold(x, y) {
				return nil
			}
		}
	}
	return Problem("“" + b.Opts[0] + "” is not one of the choices. They are: " + strings.Join(first(a.Opts, 12), ", ") + ".")
}

func first(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string{}, s[:n]...), "…")
	}
	return s
}

func (t *Types) call(n *Node, in []string, args []Type, get func(int, ...string) error, cond func(int) error) (Type, error) {
	use := Problem("Use it like this: " + functions[n.Name].use)
	switch n.Name {
	case "shown":
		if t.Parts == nil {
			return Type{}, Problem("“shown” works only in the expectations of an example.")
		}
		if n.Args[0].Op != "text" {
			return Type{}, use
		}
		if !t.Parts[n.Args[0].Val.Text] {
			return Type{}, Problem("The result has no part “" + n.Args[0].Val.Text + "”.")
		}
		return Type{Kind: Bool}, nil
	case "lookup", "tier", "sum", "rows", "lowest", "highest":
		c := n.Args[0]
		if c.Op != "col" {
			return Type{}, use
		}
		_, ct, err := t.column(c)
		if err != nil {
			return Type{}, err
		}
		from := 1
		if n.Name == "tier" {
			if n.Args[1].Op != "col" || n.Args[1].Tab != c.Tab {
				return Type{}, use
			}
			_, ft, err := t.column(n.Args[1])
			if err != nil {
				return Type{}, err
			}
			v, err := t.Infer(n.Args[2], in...)
			if err != nil {
				return Type{}, err
			}
			if ft.Kind != Num && ft.Kind != Date || ft.Kind != v.Kind {
				return Type{}, use
			}
			if ft.Dim != v.Dim {
				return Type{}, mixed("compare", ft.Dim, v.Dim)
			}
			from = 3
		}
		for _, x := range in {
			if x == c.Tab {
				return Type{}, Problem("The table “" + c.Tab + "” is used inside of itself.")
			}
		}
		if err := get(from, c.Tab); err != nil {
			return Type{}, err
		}
		for i := from; i < len(n.Args); i++ {
			if err := cond(i); err != nil {
				return Type{}, err
			}
		}
		switch {
		case n.Name == "rows":
			return Type{Kind: Num}, nil
		case n.Name == "sum" && ct.Kind != Num, (n.Name == "lowest" || n.Name == "highest") && ct.Kind != Num && ct.Kind != Date:
			return Type{}, Problem("“" + n.Name + "” needs a column with numbers.")
		}
		return ct, nil
	}
	if err := get(0); err != nil {
		return Type{}, err
	}
	switch n.Name {
	case "if":
		if err := cond(0); err != nil {
			return Type{}, err
		}
		if args[1].Kind != args[2].Kind {
			return Type{}, Problem("The two results of “if” must be of the same kind.")
		}
		if args[1].Dim != args[2].Dim {
			return Type{}, mixed("choose between", args[1].Dim, args[2].Dim)
		}
		args[1].Opts = both(args[1].Opts, args[2].Opts)
		return args[1], nil
	case "default":
		if args[0].Kind != args[1].Kind {
			return Type{}, Problem("Both sides of “default” must be of the same kind.")
		}
		if args[0].Dim != args[1].Dim {
			return Type{}, mixed("choose between", args[0].Dim, args[1].Dim)
		}
		args[0].Opts = both(args[0].Opts, args[1].Opts)
		return args[0], nil
	case "answered":
		return Type{Kind: Bool}, nil
	case "round", "up", "down":
		if args[0].Kind != Num || len(args) == 2 && args[1].Kind != Num {
			return Type{}, use
		}
		if len(args) == 1 && args[0].Dim != "" || len(args) == 2 && args[0].Dim != args[1].Dim {
			return Type{}, Problem("Give “" + n.Name + "” a step with the same unit, for example " + functions[n.Name].use + ".")
		}
		return args[0], nil
	case "min", "max":
		for _, b := range args[1:] {
			if b.Kind != args[0].Kind || b.Kind != Num && b.Kind != Date {
				return Type{}, Problem("“" + n.Name + "” compares numbers or dates.")
			}
			if b.Dim != args[0].Dim {
				return Type{}, mixed("compare", args[0].Dim, b.Dim)
			}
		}
		return args[0], nil
	case "has":
		if args[0].Kind != Many && args[0].Kind != Text || args[1].Kind != Text {
			return Type{}, use
		}
		return Type{Kind: Bool}, known(args[0], args[1])
	case "count":
		if args[0].Kind != Many {
			return Type{}, use
		}
		return Type{Kind: Num}, nil
	case "days":
		if args[0].Kind != Date || args[1].Kind != Date {
			return Type{}, use
		}
		return Type{Kind: Num, Dim: "h"}, nil
	}
	return Type{}, use
}

func both(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	return append(append([]string{}, a...), b...)
}
