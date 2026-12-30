import { faBook, faFilm, faFolder, faImage, faMusic, faTv, faVideo, type IconDefinition } from '@fortawesome/free-solid-svg-icons';

// The library's type as an icon: films, TV, music, books, photos or videos.
export function libraryTypeIcon(type: string | null): IconDefinition {
  const t = (type ?? '').toLowerCase();
  if (t.includes('movie')) return faFilm;
  if (t.includes('show') || t.includes('tv') || t.includes('series')) return faTv;
  if (t.includes('artist') || t.includes('music')) return faMusic;
  if (t.includes('book')) return faBook;
  if (t.includes('photo')) return faImage;
  if (t.includes('video')) return faVideo;
  return faFolder;
}
