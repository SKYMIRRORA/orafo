package data

import (
	"fmt"
	"github.com/google/uuid"
	"orafo/internal/domain"
)

func (x *commandTx) initializeTemplate(kind string, tracks map[string]string) error {
	create := func(slot, entityType, title string, properties domain.Row, xpos, ypos float64) (string, error) {
		id := uuid.NewSHA1(uuid.NameSpaceURL, []byte(x.c.CommandID+":template:"+slot)).String()
		if e := domain.ValidateEntityProperties(entityType, properties); e != nil {
			return "", e
		}
		if e := x.insert("entity", domain.Row{"id": id, "type": entityType, "title": title, "content": "", "properties": properties}); e != nil {
			return "", e
		}
		if e := x.insert("boardItem", domain.Row{"id": uuid.NewSHA1(uuid.NameSpaceURL, []byte(id+":placement")).String(), "board_id": x.project["board_id"], "entity_id": id, "x": xpos, "y": ypos}); e != nil {
			return "", e
		}
		return id, nil
	}
	switch kind {
	case "visual":
		_, e := create("artboard", "design", "主视觉设计", domain.Row{"schemaVersion": 1, "width": 1080, "height": 1080, "background": "#19372f", "elements": []any{}}, 100, 80)
		return e
	case "narrative":
		if _, e := create("script", "script", "故事脚本", domain.Row{}, 80, 80); e != nil {
			return e
		}
		for i, title := range []string{"开场", "主体", "细节", "收束"} {
			id, e := create(fmt.Sprintf("shot-%d", i+1), "shot", fmt.Sprintf("%02d · %s", i+1, title), domain.Row{"durationSeconds": 4, "shotNumber": i + 1}, 460+float64(i%2)*360, 80+float64(i/2)*440)
			if e != nil {
				return e
			}
			if e = x.insert("clip", domain.Row{"id": uuid.NewSHA1(uuid.NameSpaceURL, []byte(id+":placeholder")).String(), "timeline_id": x.project["timeline_id"], "entity_id": id, "kind": "placeholder", "track_id": tracks["video"], "start_tick": i * 4000, "source_in_tick": 0, "duration_tick": 4000, "source_timebase": 1000, "timebase": 1000, "playback_rate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}); e != nil {
				return e
			}
		}
		return nil
	case "audio":
		if _, e := create("script", "text", "旁白与文稿", domain.Row{}, 80, 80); e != nil {
			return e
		}
		_, e := create("audio-reference", "audio", "声音参考", domain.Row{}, 460, 80)
		return e
	}
	return nil
}
