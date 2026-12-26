package scenarios

import "testing"

var cases = []string{
	1:/*want required title*/ "case1",
	0: "Positive: valid",
}

func TestTables(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, name := range cases {
		t.Run(name, func(*testing.T) {})
	}
	names, other := /*want required required*/ [2]string{"Edge: first"}, 1
	_ = other
	for _, name := range names {
		t.Run(name, func(*testing.T) {})
	}
	var sparse = /*want required required*/ []struct{ name string }{3: {name: "Positive: present"}}
	for _, tc := range sparse {
		t.Run((tc).name, func(*testing.T) {})
	}
	for _, tc := range []struct{ name string }{
		{ /*want title*/ "case1"},
		{ /*want title*/ "case1"},
	} {
		t.Run("Positive: "+(tc).name, func(*testing.T) {})
	}
	for _, p := range []string{ /*want required title*/ "case"} {
		for _, row := range []struct{ name string }{
			{name: p + "1"},
		} {
			t.Run(row.name, func(*testing.T) {})
		}
	}
	for _, name := range /*want required required*/ [1000000]string{} {
		t.Run(name, func(*testing.T) {})
	}
}

func TestTableReads(t *testing.T) {
	t.Attr("feature", "Storage")
	names := []string{ /*want required title*/ "case1"}
	t.Log(len(names), names[0])
	for _, name := range names {
		t.Run(name, func(*testing.T) {})
	}
	for _, name := range []string{
		/*want dynamic*/ t.Name(),
		/*want dynamic*/ t.Name(),
	} {
		t.Run(name, func(*testing.T) {})
	}
	for _, name := range []string{"Positive: loaded"} {
		name = t.Name()
		t.Run( /*want dynamic*/ name, func(*testing.T) {})
	}
	for _, tc := range []struct{ name string }{{"Edge: storage"}} {
		tc.name = t.Name()
		t.Run( /*want dynamic*/ tc.name, func(*testing.T) {})
	}
}

func TestRegistrationExpressions(t *testing.T) {
	t.Attr("feature", "Storage")
	t.Attr("tag",
		/*want dynamic*/ label(t.Run( /*want required title*/ "case1", func(*testing.T) {})))
	/*want placement*/ t.Attr("tag", "registered")
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"Edge: present", t.Run( /*want required title*/ "case2", func(*testing.T) {})},
	} {
		t.Run(tc.name, func(*testing.T) {})
	}
	t.Run( /*want dynamic*/ label(t.Run( /*want required title*/ "case3", func(*testing.T) {})), func(*testing.T) {})
}

func label(bool) string { return "Edge: value" }

func TestCapturedRows(t *testing.T) {
	t.Attr("feature", "Payments")
	for _, tc := range []struct{ name, layer string }{
		{"Positive: paid", "unit"},
		{ /*want required title*/ "case1",
			/*want value*/ "urgent"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			t.Attr("layer", tc.layer)
		})
	}
	for _, name := range []string{
		"Negative: declined",
		/*want required title*/ "case2",
	} {
		captured := name
		t.Run(captured, func(*testing.T) {})
	}
	for _, name := range []string{"Positive: paid"} {
		name := name
		name = t.Name()
		t.Run( /*want dynamic*/ name, func(*testing.T) {})
	}
}

func TestCapturedAttribute(t *testing.T) {
	t.Attr("feature", "Payments")
	for _, tc := range []struct{ layer string }{
		{"unit"},
		{ /*want value*/ "fast"},
	} {
		row := tc
		t.Run("Edge: retry", func(t *testing.T) {
			t.Attr("layer", row.layer)
		})
	}
}

func TestNestedCopies(t *testing.T) {
	t.Attr("feature", "Payments")
	type row struct{ name string }
	for _, tc := range []row{
		{"Positive: paid"},
		{ /*want required title*/ "case1"},
	} {
		tc := tc
		for _, nested := range []row{{"Edge: retry"}, tc} {
			t.Run(nested.name, func(*testing.T) {})
		}
	}
}

type mutableRow struct{ name string }

func (r *mutableRow) rename()     { r.name = "case1" }
func (r mutableRow) read() string { return r.name }

func TestMethodReceivers(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, r := range []mutableRow{{"Edge: original"}} {
		r.rename()
		t.Run( /*want dynamic*/ r.name, func(*testing.T) {})
	}
	for _, r := range []mutableRow{{"Edge: original"}} {
		copied := r
		copied.rename()
		t.Run( /*want dynamic*/ copied.name, func(*testing.T) {})
		t.Run(r.name, func(*testing.T) {})
	}
	rows := []mutableRow{{"Edge: original"}}
	change := rows[0].rename
	change()
	for _, r := range rows {
		t.Run( /*want dynamic*/ r.name, func(*testing.T) {})
	}
	for _, r := range []mutableRow{{ /*want required title*/ "case1"}} {
		t.Log(r.read())
		t.Run(r.name, func(*testing.T) {})
	}
}

func TestComputedKeys(t *testing.T) {
	t.Attr("feature", "Sales")
	t.Attr(
		/*want key*/ t.Name(),
		"direct",
	)
	for _, tc := range []struct{ key, val string }{
		{ /*want key*/ t.Name(), "unit"},
		{ /*want key*/ t.Name(), "e2e"},
		{"layer", "unit"},
	} {
		t.Run("Positive: check", func(t *testing.T) {
			t.Attr(tc.key, tc.val)
		})
	}
}

func TestReferencedFields(t *testing.T) {
	t.Attr("feature", "Sales")
	type row struct {
		name    string
		payload *mutableRow
		headers map[string]string
		data    []byte
	}
	rows := []row{
		{"Edge: retry", new(mutableRow), map[string]string{}, []byte{0}},
		{ /*want required title*/ "case1", new(mutableRow), map[string]string{}, []byte{1}},
	}
	rows[0].payload.rename()
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			r.payload.rename()
			r.payload.name = "changed"
			r.headers["id"] = "request"
			r.data[0]++
		})
	}
	for _, r := range []struct {
		*mutableRow
		title string
	}{
		{new(mutableRow),
			/*want required title*/ "case2"},
	} {
		r.rename()
		t.Run(r.title, func(*testing.T) {})
	}
	rows2 := []mutableRow{{"Edge: original"}}
	rows2[0].name = t.Name()
	for _, r := range rows2 {
		t.Run( /*want dynamic*/ r.name, func(*testing.T) {})
	}
}

func TestJoinedFields(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, r := range []struct{ prefix, name, layer string }{
		{"Positive: ",
			/*want title value*/ "case1", "fast"},
		{"Positive: ",
			/*want title value*/ "case1", "fast"},
	} {
		t.Run(r.prefix+r.name, func(t *testing.T) {
			t.Attr("layer", r.layer+"-"+r.name)
		})
	}
}

func TestComputedPrefix(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, prefix := range []string{t.Name()} {
		for _, row := range []struct{ prefix, name string }{
			{prefix,
				/*want dynamic key dynamic*/ "first"},
			{prefix,
				/*want dynamic key dynamic*/ "second"},
		} {
			t.Run(row.prefix+row.name, func(t *testing.T) {
				t.Attr(row.prefix+row.name, "unit")
				t.Attr("tag", row.prefix+row.name+"-suffix")
			})
		}
	}
}

func TestSharedComputation(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, row := range []struct{ name string }{{"first"}, {"second"}} {
		t.Run( /*want dynamic*/ t.Name()+"/"+row.name, func(t *testing.T) {
			t.Attr( /*want key*/ t.Name()+row.name, "unit")
			t.Attr("tag",
				/*want dynamic*/ t.Name()+("/"+row.name))
			t.Attr("tag", row.name+
				/*want dynamic*/ t.Name())
		})
	}
}

func TestRowCallbacks(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, prefix := range []string{"unit",
		/*want value*/ "fast"} {
		for _, row := range []struct {
			name string
			run  func(*testing.T)
		}{
			{name: "Positive: pay", run: checkPayment},
			{name: /*want title*/ "case1", run: checkPayment},
			{"Edge: refund", func(t *testing.T) { t.Attr("layer", prefix) }},
		} {
			row := row
			t.Run(row.name, row.run)
		}
	}
}

func checkPayment(t *testing.T) {
	t.Attr("category",
		/*want category*/ "negative")
}

func TestCallbackElements(t *testing.T) {
	t.Attr("feature", "Sales")
	for _, callback := range []func(*testing.T){
		/*want dynamic*/ nil,
		checkPayment,
		func(t *testing.T) {
			t.Attr("title",
				/*want title*/ "case2")
		},
	} {
		t.Run("Negative: retry", callback)
	}
}

func retryRows() []struct{ name string } {
	return []struct{ name string }{
		{"Positive: timeout"},
		{ /*want title*/ "Positive: case1"},
	}
}

func arrayRows() [1]string { return [1]string{"Edge: repeat"} }

func changedRows() []string {
	rows := []string{"Positive: granted"}
	rows[0] = "case1"
	return rows
}

func TestTableFactories(t *testing.T) {
	t.Attr("feature", "Recovery")
	for _, row := range retryRows() {
		t.Run(row.name, func(*testing.T) {})
	}
	for _, name := range arrayRows() {
		t.Run(name, func(*testing.T) {})
	}
	for _, name := range changedRows() {
		t.Run( /*want dynamic*/ name, func(*testing.T) {})
	}
	for _, row := range retryRows() {
		row.name = t.Name()
		t.Run( /*want dynamic*/ row.name, func(*testing.T) {})
	}
}
