package clientview

import "finga/internal/shared/gamedata"

// Outfits are the wardrobe's pieces and the feats that give them, for its grid and its "how to get".
type Outfits struct {
	Pieces []OutfitPiece `json:"pieces"`
	Feats  []OutfitFeat  `json:"feats"`
}

// OutfitPiece is a piece's id, slot, the look the client draws it with, its name and stars, a weapon's kind and where it comes from, without the chances.
type OutfitPiece struct {
	ID    string         `json:"id"`
	Slot  string         `json:"slot"`
	Look  string         `json:"look"`
	Name  string         `json:"name"`
	Stars int            `json:"stars"`
	Kind  *string        `json:"kind" tstype:"string | null"`
	From  []OutfitSource `json:"from"`
}

// OutfitSource is where a piece comes from: kind is boss, rank, quest or feat, id which.
type OutfitSource struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// OutfitFeat is a feat's id and name.
type OutfitFeat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// OutfitsOf is the wardrobe's view.
func OutfitsOf(d *gamedata.Data) Outfits {
	out := Outfits{Pieces: make([]OutfitPiece, 0, len(d.Pieces())), Feats: make([]OutfitFeat, 0, len(d.Feats()))}
	for _, p := range d.Pieces() {
		piece := OutfitPiece{
			ID:    p.ID,
			Slot:  string(p.Slot),
			Look:  p.Look,
			Name:  p.Name,
			Stars: p.Stars,
			From:  make([]OutfitSource, 0, len(p.From)),
		}
		if p.Kind != "" {
			kind := string(p.Kind)
			piece.Kind = &kind
		}
		for _, s := range p.From {
			piece.From = append(piece.From, sourceOf(s))
		}
		out.Pieces = append(out.Pieces, piece)
	}
	for _, f := range d.Feats() {
		out.Feats = append(out.Feats, OutfitFeat{ID: f.ID, Name: f.Name})
	}
	return out
}

// sourceOf names the one thing a piece's source says, in the order the data files try them.
func sourceOf(s gamedata.PieceSource) OutfitSource {
	switch {
	case s.Boss != "":
		return OutfitSource{Kind: "boss", ID: s.Boss}
	case s.Rank != "":
		return OutfitSource{Kind: "rank", ID: s.Rank}
	case s.Quest != "":
		return OutfitSource{Kind: "quest", ID: s.Quest}
	default:
		return OutfitSource{Kind: "feat", ID: s.Feat}
	}
}
