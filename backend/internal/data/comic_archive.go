package data

import "orafo/internal/domain"

// Comic local part IDs are never run through the generic global id remapper.
// Only declared Entity/Asset/Take references acquire a new project lineage.
func remapComicArchive(p domain.ComicPropertiesV1, ids map[string]string) domain.ComicPropertiesV1 {
	return remapComicReferences(p, ids, true)
}
func remapComicReferences(p domain.ComicPropertiesV1, ids map[string]string, reset bool) domain.ComicPropertiesV1 {
	mapID := func(id string) string {
		if v, ok := ids[id]; ok {
			return v
		}
		return id
	}
	pin := func(v domain.ComicImagePinV1) domain.ComicImagePinV1 {
		v.TakeID = mapID(v.TakeID)
		v.AssetID = mapID(v.AssetID)
		return v
	}
	if p.Comic.Book != nil {
		for i, id := range p.Comic.Book.PageOrder {
			p.Comic.Book.PageOrder[i] = mapID(id)
		}
	}
	if p.Comic.Page != nil {
		p.Comic.Page.BookEntityID = mapID(p.Comic.Page.BookEntityID)
	}
	if p.Comic.Panel != nil {
		p.Comic.Panel.ShotEntityID = mapID(p.Comic.Panel.ShotEntityID)
		for i := range p.Comic.Panel.Anchors {
			a := &p.Comic.Panel.Anchors[i]
			a.SpeakerEntityID = mapID(a.SpeakerEntityID)
			if reset {
				a.SpeakerRevision = 1
			}
			a.Source = pin(a.Source)
		}
	}
	for i := range p.Elements {
		l := &p.Elements[i]
		l.AssetID = mapID(l.AssetID)
		if l.ImageSource != nil {
			v := pin(*l.ImageSource)
			l.ImageSource = &v
		}
		if l.Placement != nil {
			l.Placement.SourceEntityID = mapID(l.Placement.SourceEntityID)
		}
	}
	return p
}
