-- +goose Up
-- What each character has uncovered of each place below (dungeon-maps.md section 4): the bitmap of 2 m cells as explore.Encode writes it, and how many reachable cells it holds, for the percentage. One row a character and place, replaced by the world's checkpoint when it changed; a region never has one.
CREATE TABLE explored (
  character_id uuid NOT NULL REFERENCES characters (id),
  place_id     text NOT NULL,                   -- a place below's map id
  cells        bytea NOT NULL,
  explored     int NOT NULL CHECK (explored >= 0),
  created_at   timestamptz NOT NULL,
  updated_at   timestamptz NOT NULL,
  PRIMARY KEY (character_id, place_id)
);

-- +goose Down
DROP TABLE explored;
