import { doc as termsDoc, meta as termsMeta } from './legal/terms';
import { doc as privacyDoc, meta as privacyMeta } from './legal/privacy';
import { doc as cookiesDoc, meta as cookiesMeta } from './legal/cookies';
import { doc as refundDoc, meta as refundMeta } from './legal/refund';
import { doc as safetyDoc, meta as safetyMeta } from './legal/safety';
import { doc as communityDoc, meta as communityMeta } from './legal/community';
import { doc as copyrightDoc, meta as copyrightMeta } from './legal/copyright';
import { doc as advertisingDoc, meta as advertisingMeta } from './legal/advertising';
import { doc as complaintsDoc, meta as complaintsMeta } from './legal/complaints';

export const documents = [
  { meta: termsMeta, doc: termsDoc },
  { meta: privacyMeta, doc: privacyDoc },
  { meta: cookiesMeta, doc: cookiesDoc },
  { meta: refundMeta, doc: refundDoc },
  { meta: safetyMeta, doc: safetyDoc },
  { meta: communityMeta, doc: communityDoc },
  { meta: copyrightMeta, doc: copyrightDoc },
  { meta: advertisingMeta, doc: advertisingDoc },
  { meta: complaintsMeta, doc: complaintsDoc },
];
