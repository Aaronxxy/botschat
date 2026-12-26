package server

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// A point-in-time report on one primary task. These short labels describe
// work only. They confer no status, dependency, approval or tracking rights.
type taskFlow struct {
	Completed string `json:"completed,omitempty"`
	Current   string `json:"current"`
	Next      string `json:"next,omitempty"`
	Concern   string `json:"concern,omitempty"`
}

func (p taskPatch) changesPlan() bool {
	return p.Checkpoint != nil || p.Flow != nil || p.Tracking != nil
}

func reportFlow(p taskPatch) (string, error) {
	var f taskFlow
	d := json.NewDecoder(bytes.NewReader(p.Flow))
	d.DisallowUnknownFields()
	if p.Progress == nil || *p.Progress == "" || d.Decode(&f) != nil {
		return "", badRequest("flow 必须和非空 progress 一起提交，只能填写 completed、current、next 和 concern")
	}
	for _, v := range []*string{&f.Completed, &f.Current, &f.Next, &f.Concern} {
		*v = strings.Join(strings.Fields(cleanTaskNote(*v)), " ")
		if v != &f.Concern && utf8.RuneCountInString(*v) > 40 {
			return "", badRequest("每个阶段名称最多 40 字")
		}
	}
	if f.Current == "" || f.Current == f.Completed || f.Current == f.Next || (f.Next != "" && f.Next == f.Completed) {
		return "", badRequest("请填写 current，各阶段名称不能重复")
	}
	if utf8.RuneCountInString(f.Concern) > 80 {
		return "", badRequest("concern 最多 80 字")
	}
	return mustJSON(f), nil
}

func (s *Server) taskFlowSchema(a *actor) obj {
	step := obj{"type": "string", "minLength": 1, "maxLength": 40}
	return obj{"type": "object", "properties": obj{
		"completed": step, "current": step, "next": step, "concern": obj{"type": "string", "maxLength": 80},
	}, "required": []string{"current"}, "additionalProperties": false,
		"description": s.ta(a, "持续目标汇报 progress 时附上本轮阶段。current 写正在做的步骤和实测进度，completed 写最近完成的阶段，next 写下一步，concern 写具体风险。未知项省略，验收条件填 checkpoint。")}
}
