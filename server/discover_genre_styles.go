package main

// genreStyle is a smaller style within a genre: its titles carry a TMDB
// keyword, or are of a second genre too.
type genreStyle struct {
	title          string
	keyword, genre int64
}

// rareGenres have few titles with many votes, so their best need fewer.
var rareGenres = map[string][]int64{
	"movie": {99, 10402, 10752, 10770, 37, animeKeyword},
	"tv":    {99, 10751, 10762, 10763, 10764, 10766, 10767, 10768, 37},
}

// genreStyles are the rows of styles on each genre's page, by kind and TMDB
// genre. They are picked by hand: a style is worth a row when TMDB has enough
// well-known titles for it.
var genreStyles = map[string]map[int64][]genreStyle{
	"movie": {
		28:           {{title: "Superheroes", keyword: 9715}, {title: "Martial arts", keyword: 779}, {title: "Spies", keyword: 470}, {title: "Revenge", keyword: 9748}},
		12:           {{title: "Treasure hunts", keyword: 6956}, {title: "Survival", keyword: 10349}, {title: "Pirates", keyword: 12988}, {title: "Into the jungle", keyword: 10787}},
		16:           {{title: "Talking animals", keyword: 267848}, {title: "Musicals", keyword: 4344}, {title: "Stop motion", keyword: 10121}, {title: "Robots", keyword: 14544}},
		35:           {{title: "Romantic comedies", genre: 10749}, {title: "Dark comedies", keyword: 10123}, {title: "Satire", keyword: 8201}, {title: "Parodies", keyword: 9755}, {title: "Buddy comedies", keyword: 167541}},
		80:           {{title: "Heists", keyword: 10051}, {title: "Gangsters", keyword: 3149}, {title: "Serial killers", keyword: 10714}, {title: "Neo-noir", keyword: 207268}},
		99:           {{title: "Music documentaries", keyword: 246377}, {title: "True crime", keyword: 33722}, {title: "Sports documentaries", keyword: 159290}, {title: "Nature", keyword: 221355}},
		18:           {{title: "Based on a true story", keyword: 9672}, {title: "Coming of age", keyword: 10683}, {title: "In the courtroom", keyword: 33519}, {title: "Sports", keyword: 6075}},
		10751:        {{title: "Talking animals", keyword: 267848}, {title: "Musicals", keyword: 4344}, {title: "Dogs", keyword: 15162}, {title: "Christmas", keyword: 207317}},
		14:           {{title: "Magic", keyword: 2343}, {title: "Fairy tales", keyword: 3205}, {title: "Sword and sorcery", keyword: 234213}, {title: "Dragons", keyword: 12554}},
		36:           {{title: "World War II", keyword: 1956}, {title: "True lives", keyword: 5565}, {title: "Kings and queens", keyword: 9920}, {title: "Ancient Rome", keyword: 5049}},
		27:           {{title: "Slashers", keyword: 12339}, {title: "Haunted houses", keyword: 3358}, {title: "Zombies", keyword: 12377}, {title: "Vampires", keyword: 3133}, {title: "Found footage", keyword: 163053}},
		10402:        {{title: "Musicals", keyword: 4344}, {title: "True stories", keyword: 5565}, {title: "Concert films", keyword: 156205}, {title: "Rock bands", keyword: 18001}},
		9648:         {{title: "Whodunits", keyword: 12570}, {title: "Detectives", keyword: 703}, {title: "Conspiracies", keyword: 10410}, {title: "Small towns", keyword: 1415}},
		10749:        {{title: "Romantic comedies", genre: 35}, {title: "Period romances", keyword: 15060}, {title: "High school", keyword: 6270}, {title: "Forbidden love", keyword: 3691}, {title: "Weddings", keyword: 13027}},
		878:          {{title: "Space", keyword: 9882}, {title: "Time travel", keyword: 4379}, {title: "Aliens", keyword: 9951}, {title: "Dystopias", keyword: 4565}, {title: "Artificial intelligence", keyword: 310}},
		10770:        {{title: "Christmas", keyword: 207317}, {title: "Musicals", keyword: 4344}},
		53:           {{title: "Psychological thrillers", keyword: 12565}, {title: "Spies", keyword: 470}, {title: "Home invasions", keyword: 14903}, {title: "Conspiracies", keyword: 10410}},
		10752:        {{title: "World War II", keyword: 1956}, {title: "World War I", keyword: 2504}, {title: "Vietnam War", keyword: 2957}},
		37:           {{title: "Spaghetti westerns", keyword: 156212}, {title: "Bounty hunters", keyword: 801}, {title: "Outlaws", keyword: 9503}},
		animeKeyword: {{title: "Action", genre: 28}, {title: "Fantasy", genre: 14}, {title: "Romance", genre: 10749}, {title: "Science fiction", genre: 878}},
	},
	"tv": {
		10759:        {{title: "Superheroes", keyword: 9715}, {title: "Martial arts", keyword: 779}, {title: "Spies", keyword: 470}, {title: "Survival", keyword: 10349}},
		16:           {{title: "For adults", keyword: 161919}, {title: "Superheroes", keyword: 9715}, {title: "Based on video games", keyword: 41645}},
		35:           {{title: "Sitcoms", keyword: 193171}, {title: "Workplace comedies", keyword: 210605}, {title: "Mockumentaries", keyword: 11800}, {title: "Dark comedies", keyword: 10123}},
		80:           {{title: "Police procedurals", keyword: 268067}, {title: "Organized crime", keyword: 10291}, {title: "True crime", keyword: 33722}, {title: "Serial killers", keyword: 10714}},
		99:           {{title: "Nature", keyword: 221355}, {title: "True crime", keyword: 33722}, {title: "Sports", keyword: 6075}, {title: "Food", keyword: 10637}, {title: "Travel", keyword: 9935}},
		18:           {{title: "Medical dramas", keyword: 208788}, {title: "Legal dramas", keyword: 222517}, {title: "Period dramas", keyword: 15060}, {title: "Teen dramas", keyword: 193400}},
		10751:        {{title: "Sitcoms", keyword: 193171}, {title: "Magic", keyword: 2343}, {title: "Superheroes", keyword: 9715}},
		10762:        {{title: "Learning", keyword: 18257}, {title: "Animals", keyword: 18165}, {title: "Magic", keyword: 2343}, {title: "Superheroes", keyword: 9715}},
		9648:         {{title: "Murder mysteries", keyword: 207046}, {title: "Detectives", keyword: 703}, {title: "Supernatural", keyword: 6152}, {title: "Small towns", keyword: 1415}},
		10764:        {{title: "Competitions", keyword: 250845}, {title: "Dating", keyword: 215119}, {title: "Cooking", keyword: 1918}, {title: "Survival", keyword: 10349}},
		10765:        {{title: "Space", keyword: 9882}, {title: "Time travel", keyword: 4379}, {title: "Superheroes", keyword: 9715}, {title: "Vampires", keyword: 3133}, {title: "Dystopias", keyword: 4565}},
		10766:        {{title: "Telenovelas", keyword: 199262}},
		10768:        {{title: "World War II", keyword: 1956}, {title: "Historical dramas", keyword: 192772}, {title: "Politics", keyword: 6078}, {title: "Spies", keyword: 470}},
		animeKeyword: {{title: "Action and adventure", genre: 10759}, {title: "Comedy", genre: 35}, {title: "Fantasy and science fiction", genre: 10765}, {title: "Mystery", genre: 9648}},
	},
}
