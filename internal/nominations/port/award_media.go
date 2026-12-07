package port

type AwardCardMaker interface {
	ComposeFaceOffCard(firstPhoto, secondPhoto, firstName, secondName, destination string) (string, error)
	CrownPhoto(source, destination string) (string, error)
}
