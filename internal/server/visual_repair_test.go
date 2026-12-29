package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckedVisualRepairs(t *testing.T) {
	const table = `<Table data={[{area:"南区",km:158},{area:"北区",km:0}]} columns={["area","distance"]}/>`
	const total = `<Metirc label={tr("行程数","Trips")} value={item[2]} unit="次"/>`
	const fixed = `<Metric label={tr("行程数","Trips")} value={item[2]} unit="次"/>`
	for _, tc := range []struct {
		in, out string
		count   int
	}{
		{total, fixed, 1},
		{table, strings.Replace(table, "distance", "km", 1), 1},
		{`<Table data={[{"km":1,"area":"E"}]} columns={["area","KM"]}/>`, `<Table data={[{"km":1,"area":"E"}]} columns={["area","km"]}/>`, 1},
		{`function App(){return <Stack>` + total + table + `</Stack>}`, `function App(){return <Stack>` + fixed + strings.Replace(table, "distance", "km", 1) + `</Stack>}`, 2},
		{`<Table columns={['area','distance']} data={[{area:'华东',km:28}]}/>`, `<Table columns={['area','km']} data={[{area:'华东',km:28}]}/>`, 1},
		{`<Metric label="项目" vlaue={n+1}/>`, `<Metric label="项目" value={n+1}/>`, 1},
		{`<Metric label={tr("项目","Count")} vlaue={n+1}/>`, `<Metric label={tr("项目","Count")} value={n+1}/>`, 1},
		{`<Metric lable="净值" value={0}/>`, `<Metric label="净值" value={0}/>`, 1},
		{`<Metric label="A" value=10.5/>`, `<Metric label="A" value={10.5}/>`, 1},
		{`function App() { return <Text>正在核对`, `function App() { return <Text>正在核对</Text>}`, 1},
		{`<Stack><Text>本期</Txet></Stack>`, `<Stack><Text>本期</Text></Stack>`, 1},
		{`<Stack>` + total + total + total + `</Stack>`, `<Stack>` + fixed + fixed + total + `</Stack>`, 2},
	} {
		v := messageVisual{JSX: tc.in, Checked: true}
		repairVisual(&v)
		if v.JSX != tc.out || v.OriginalJSX != tc.in || v.Repairs != tc.count {
			t.Errorf("input %s got %+v", tc.in, v)
		}
	}
}

func TestCheckedVisualPreservesUnverifiedSource(t *testing.T) {
	const typo = `<Metirc label="模拟" value={123}/>`
	for _, src := range []string{
		`function App(){const Metirc=()=>null; return ` + typo + `}`,
		`function App(){const Metric=()=>null; return ` + typo + `}`,
		`function App(){return <Text>{'` + typo + `'}</Text>}`,
		`function App(){ /* ` + typo + ` */ return null }`,
		`<Other.Metirc/>`,
		`<Metric label="vlaue=0" hint=" vlaue=123"/>`,
		`<Metric label={tr("abc vlaue=0","Count")} hint="nothing"/>`,
		`<Metric label="示例" vlaue={3} value={2}/>`,
		`<Table data={['km']} data={['KM']}/>`,
		`<Table columns={['km']} columns={['KM']}/>`,
		`<Table columns={['area','distance']} data={[{area:'华东',km:28,net:130}]}/>`,
		`<Table data={[{id:2,km:1,balance:3}]} columns={["id","distance"]}/>`,
		`<Table data={[{id:2,km:1},{id:3}]} columns={["id","distance"]}/>`,
		`<Table data={[{km:1}]} columns={[{key:"distance",label:"总收益"}]}/>`,
		`<Table data={[{balance:321}]} columns={["missing"]}/>`,
		`<Table data={[{km:123}]} columns={["net"]}/>`,
		`<Table data={rows} columns={["distance"]}/>`,
		`<Metric value="100" label="数字字符串"/>`,
		`<GeoMap data={{type:"Point",coordinates:[30,114]}}/>`,
		`function App(){return <Text>{ untrusted(`,
		`<Text>{42}</Text>`,
	} {
		v := messageVisual{JSX: src, Checked: true}
		repairVisual(&v)
		if v.JSX != src || v.OriginalJSX != "" || v.Repairs != 0 {
			t.Errorf("unexpected edit %+v", v)
		}
	}
	v := messageVisual{JSX: typo}
	repairVisual(&v)
	if v.JSX != typo {
		t.Fatal("legacy JSX edited")
	}
}

func TestVisualRepairStoredOnceAtSource(t *testing.T) {
	e := newEnv(t)
	h := e.human("parent")
	g := h.group("views")
	a := e.agent(h, "Analyst", g)
	const src = `<Table data={[{area:"南区",km:158}]} columns={["area","distance"]}/>`
	req := obj{"text": "总计 84 单\n```pichat-ui {\"checked\":true}\n" + src + "\n```", "opKey": "repair-once", "ignoreNew": true}
	res := a.send(g, req)
	m := res["message"].(obj)
	check := func(m obj) {
		v := m["meta"].(obj)["visuals"].([]any)[0].(obj)
		if v["jsx"] != strings.Replace(src, "distance", "km", 1) || v["originalJsx"] != src || v["repairs"] != float64(1) || !strings.HasPrefix(m["text"].(string), "总计 84 单\n") {
			t.Fatal(m)
		}
	}
	check(m)
	if dup := a.send(g, req); dup["duplicate"] != true {
		t.Fatal("duplicate repair run")
	}
	for range 3 {
		rows := h.ok("GET", "/groups/"+g+"/messages", nil)["messages"].([]any)
		last := rows[len(rows)-1].(obj)
		if m["seq"] != last["seq"] {
			t.Fatal("reading history created a second message")
		}
		check(last)
	}
	a.ok("DELETE", fmt.Sprintf("/groups/%s/messages/%.0f", g, m["seq"]), nil)
	rows := h.ok("GET", "/groups/"+g+"/messages", nil)["messages"].([]any)
	if last := rows[len(rows)-1].(obj); last["meta"] != nil || last["recalled"] != true {
		t.Fatal("original leaked after recall")
	}
}
