import type { GlobalConfig } from "payload";
import { revalidateOnGlobalChange } from "../hooks/revalidate";

export const SiteSettings: GlobalConfig = {
  slug: "site-settings",
  label: "הגדרות האתר",
  hooks: {
    afterChange: [revalidateOnGlobalChange],
  },
  fields: [
    {
      type: "collapsible",
      label: "הודעת עוגיות",
      fields: [
        {
          name: "cookieNoticeText",
          label: "טקסט ההודעה",
          type: "textarea",
          localized: true,
          admin: {
            description: "כשהשדה ריק, ההודעה לא מוצגת באתר",
          },
        },
        {
          name: "cookieNoticeLinkLabel",
          label: "טקסט הקישור",
          type: "text",
          localized: true,
        },
        {
          name: "cookieNoticeLinkPage",
          label: "עמוד מדיניות הפרטיות",
          type: "relationship",
          relationTo: "pages",
        },
        {
          name: "cookieNoticeCloseLabel",
          label: "טקסט כפתור הסגירה",
          type: "text",
          localized: true,
        },
      ],
    },
    {
      type: "collapsible",
      label: "הגדרות פוסט",
      fields: [
        {
          name: "rpPillText",
          label: "תצוגת פוסטים דומים - תג עליון",
          type: "text",
          localized: true,
        },
        {
          name: "rpTitle",
          label: "תצוגת פוסטים דומים - כותרת",
          type: "text",
          localized: true,
          required: true,
        },
        {
          name: "rpSubtitle",
          label: "תצוגת פוסטים דומים - כותרת משנה",
          type: "text",
          localized: true,
        },
      ],
    },
    {
      type: "collapsible",
      label: "הגדרות עמוד בלוג",
      fields: [
        {
          name: "featuredImage",
          label: "תמונה ראשית",
          type: "upload",
          relationTo: "media",
        },
        {
          name: "pillText",
          label: "תג עליון",
          type: "text",
          localized: true,
        },
        {
          name: "title",
          label: "כותרת",
          type: "text",
          localized: true,
          required: true,
        },
        {
          name: "subtitle",
          label: "כותרת משנה",
          type: "text",
          localized: true,
        },
      ],
    },
  ],
};
