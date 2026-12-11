package yum

// ---- Expressions ----

type Expr interface{ exprNode() }

type NumberExpr struct {
	IsInt bool
	I     int64
	F     float64
}

func (*NumberExpr) exprNode() {}

type StringExpr struct{ Raw string }

func (*StringExpr) exprNode() {}

type VarExpr struct{ Name string }

func (*VarExpr) exprNode() {}

type BoolExpr struct{ Val bool }

func (*BoolExpr) exprNode() {}

type NilExpr struct{}

func (*NilExpr) exprNode() {}

type ListExpr struct{ Items []Expr }

func (*ListExpr) exprNode() {}

// length of $list
type LengthExpr struct{ X Expr }

func (*LengthExpr) exprNode() {}

// item N of $list  (N is 1-based) or last item of $list
type ItemExpr struct {
	List  Expr
	Index Expr
	Last  bool
}

func (*ItemExpr) exprNode() {}

// join $list with $sep
type JoinExpr struct {
	List Expr
	Sep  Expr
}

func (*JoinExpr) exprNode() {}

type CallExpr struct {
	Name string
	Args []Expr
}

func (*CallExpr) exprNode() {}

type UnaryExpr struct {
	Op string
	X  Expr
}

func (*UnaryExpr) exprNode() {}

type BinaryExpr struct {
	Op   string
	L, R Expr
}

func (*BinaryExpr) exprNode() {}

// ---- Statements ----

type Node interface{ node() }

type AssignNode struct {
	Name  string
	Value Expr
	Line  int
}

func (*AssignNode) node() {}

// DeclareNode is the optional, explicit form:
//
//	make a number called $count set to 0.
type DeclareNode struct {
	Name  string
	Type  string
	Value Expr
	Line  int
}

func (*DeclareNode) node() {}

type ExprStmt struct {
	X    Expr
	Line int
}

func (*ExprStmt) node() {}

type ReturnNode struct {
	Value Expr
	Line  int
}

func (*ReturnNode) node() {}

type StopNode struct{ Line int }

func (*StopNode) node() {}

type SkipNode struct{ Line int }

func (*SkipNode) node() {}

// add $x to $list
type AddToList struct {
	Value Expr
	List  string
	Line  int
}

func (*AddToList) node() {}

// remove $x from $list
type RemoveFromList struct {
	Value Expr
	List  string
	Line  int
}

func (*RemoveFromList) node() {}

type IfNode struct {
	Branches []Branch
	ElseBody []Node
	HasElse  bool
	Line     int
}

type Branch struct {
	Cond Expr
	Body []Node
}

func (*IfNode) node() {}

type WhileNode struct {
	Cond Expr
	Body []Node
	Line int
}

func (*WhileNode) node() {}

type ForEachNode struct {
	Var  string
	List Expr
	Body []Node
	Line int
}

func (*ForEachNode) node() {}

type RepeatNode struct {
	Count Expr
	Body  []Node
	Line  int
}

func (*RepeatNode) node() {}

type ForRangeNode struct {
	Var      string
	From, To Expr
	Body     []Node
	Line     int
}

func (*ForRangeNode) node() {}

type FuncNode struct {
	Name   string
	Params []string
	Body   []Node
	Line   int
}

func (*FuncNode) node() {}
