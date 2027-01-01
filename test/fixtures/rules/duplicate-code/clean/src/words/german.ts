import type {Parcel} from './parcel';

export function aboutInGerman(parcel: Parcel): string[] {
  const {sender, day} = parcel;
  if (parcel.isLate) {
    return [sender + ' bittet um Entschuldigung', 'Es sollte ' + day + ' kommen und liegt jetzt vor der Tür'];
  }
  return [
    (parcel.isGift ? 'Ein Geschenk von ' : 'Ein Paket von ') + sender,
    day ? 'Kommt ' + day + ', bitte zu Hause sein' : 'Unterwegs zu dir',
    parcel.isGift ? 'Nicht vor dem Tag hineinsehen' : 'Bitte öffnen und den Inhalt prüfen',
  ];
}
