import type {Parcel} from './parcel';

// The same text in two languages: one form, and every sentence is another one. Not a copy.
export function aboutInEnglish(parcel: Parcel): string[] {
  const {sender, day} = parcel;
  if (parcel.isLate) {
    return [sender + ' is sorry: it is late', 'It was due ' + day + ', and is at your door now'];
  }
  return [
    (parcel.isGift ? 'A present from ' : 'A parcel from ') + sender,
    day ? 'Comes on ' + day + ', be at home' : 'On its way to you',
    parcel.isGift ? 'Do not look inside before the day' : 'Open it and check what is in it',
  ];
}
