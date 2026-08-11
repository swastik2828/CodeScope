package model

type Repository struct {
	Name	  	 string
	Root	  	 string
	Files	  	 []File
	Languages 	 []Language
	Dependencies []Dependency
}

type File struct {
	Path string
	Language string 
	Lines int
	Complexity int
}

type Language struct {
	Name string
	Count int
}

type Dependency struct {
	From string
	To string
	Type string
}