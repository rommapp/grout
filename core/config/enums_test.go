package config

import (
	"reflect"
	"testing"
)

func TestArtKindLists(t *testing.T) {
	if got, want := CoverArtKinds(), []ArtKind{ArtKindDefault, ArtKindBox2D, ArtKindBox3D, ArtKindMixImage, ArtKindMixImageV2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cover = %v", got)
	}
	if got, want := SplashArtKinds(), []ArtKind{ArtKindNone, ArtKindMarquee, ArtKindTitle}; !reflect.DeepEqual(got, want) {
		t.Fatalf("splash = %v", got)
	}
	if got, want := MarqueeArtKinds(), []ArtKind{ArtKindNone, ArtKindMarquee, ArtKindLogo}; !reflect.DeepEqual(got, want) {
		t.Fatalf("marquee = %v", got)
	}
}

func TestRomStoragesOrder(t *testing.T) {
	if got, want := RomStorages(), []RomStorage{RomStorageAuto, RomStorageSD1, RomStorageSD2, RomStorageUSB}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rom storages = %v", got)
	}
}

func TestLanguagesOrder(t *testing.T) {
	want := []Language{LanguageEnglish, LanguageGerman, LanguageSpanish, LanguageFrench, LanguageItalian, LanguagePortuguese, LanguageRussian, LanguageJapanese}
	if got := Languages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("languages = %v", got)
	}
	codes := []string{"en", "de", "es", "fr", "it", "pt", "ru", "ja"}
	for i, l := range Languages() {
		if string(l) != codes[i] {
			t.Errorf("language %d = %q, want %q", i, l, codes[i])
		}
	}
}
