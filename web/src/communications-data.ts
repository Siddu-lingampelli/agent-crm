import { api, type CalendarEvent } from './api';
export type CalendarView='month'|'week'|'day'|'agenda';
export function dayStart(date:Date){return new Date(date.getFullYear(),date.getMonth(),date.getDate());}
export function addDays(date:Date,count:number){const next=new Date(date);next.setDate(next.getDate()+count);return next;}
export function dateKey(date:Date){return `${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}-${String(date.getDate()).padStart(2,'0')}`;}
export function parseDay(value:string){const [year,month,day]=value.split('-').map(Number);return new Date(year,month-1,day);}
export function localDateTime(date:Date){return `${dateKey(date)}T${String(date.getHours()).padStart(2,'0')}:${String(date.getMinutes()).padStart(2,'0')}`;}
export function calendarRange(cursor:Date,view:CalendarView){let start=dayStart(cursor);let count=1;if(view==='month'||view==='agenda')start=new Date(cursor.getFullYear(),cursor.getMonth(),1);if(view==='month'||view==='week'){start=addDays(start,-((start.getDay()+6)%7));count=view==='month'?42:7;}else if(view==='agenda')count=new Date(cursor.getFullYear(),cursor.getMonth()+1,0).getDate();return {start,end:addDays(start,count),days:Array.from({length:count},(_,i)=>addDays(start,i))};}
export function occursOn(event:CalendarEvent,day:Date){const start=new Date(event.start_time).getTime(),end=new Date(event.end_time).getTime();return Number.isFinite(start)&&Number.isFinite(end)&&start<addDays(dayStart(day),1).getTime()&&end>dayStart(day).getTime();}
export function eventTime(event:CalendarEvent,day?:Date){if(event.all_day)return 'All day';const start=new Date(event.start_time);if(!Number.isFinite(start.getTime()))return '\u2014';if(day&&start<dayStart(day))return 'Continues';return start.toLocaleTimeString(undefined,{hour:'numeric',minute:'2-digit'});}
export function fullDate(date:Date){return date.toLocaleDateString(undefined,{weekday:'long',month:'long',day:'numeric',year:'numeric'});}
export function safeHttpURL(value:string){try{const url=new URL(value);return ['https:','http:'].includes(url.protocol)?url.href:null;}catch{return null;}}
export async function loadCalendarRange(params:{q:string;status:string;start:Date;end:Date}){let items:CalendarEvent[]=[];let total=0;do{const result=await api.calendar.list({q:params.q||undefined,status:params.status||undefined,range_start:params.start.toISOString(),range_end:params.end.toISOString(),sort:'start_time',order:'asc',limit:200,offset:items.length});total=result.total;const batch=result.items??[];if(!batch.length&&items.length<total)throw new Error('The calendar could not load all events. Refresh to try again.');items=[...items,...batch];if(total>5000)throw new Error('This range contains more than 5,000 events. Select Week or Day to narrow the view.');}while(items.length<total);return {items:items.sort((a,b)=>new Date(a.start_time).getTime()-new Date(b.start_time).getTime()),total};}
export function mailPreview(body:string,html:string){return (body||html.replace(/<(script|style)\b[^>]*>[\s\S]*?<\/\1>/gi,' ').replace(/<[^>]*>/g,' ').replace(/&nbsp;/g,' ')).replace(/\s+/g,' ').trim();}
export function sandboxEmailHTML(html:string){const sanitized=html.replace(/<\/?(html|head|body|meta)\b[^>]*>/gi,'');return `<!doctype html><html><head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'"><meta name="referrer" content="no-referrer"><style>body{font:14px/1.7 -apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;color:#1c1c1c;background:#fff;margin:16px;overflow-wrap:anywhere}img{max-width:100%;height:auto;border-radius:6px}a{color:#4a38f5}table{max-width:100%}</style></head><body>${sanitized}</body></html>`;}

function isDomainOrSubdomain(host: string, domain: string): boolean {
  return host === domain || host.endsWith(`.${domain}`);
}

const SAFE_MEDIA_ID = /^[a-zA-Z0-9_-]{4,64}$/;

export type MailMediaItem = {
  kind: 'loom' | 'youtube' | 'vimeo' | 'video' | 'meeting';
  label: string;
  url: string;
  embedUrl?: string;
};

export function extractMailMedia(text: string, html: string): MailMediaItem[] {
  const source = `${text}\n${html}`;
  const matches = source.match(/https?:\/\/[^\s"'<>()]+/gi) ?? [];
  const seen = new Set<string>();
  const items: MailMediaItem[] = [];

  for (const raw of matches) {
    const clean = raw.replace(/[.,;!?]+$/, '');
    if (seen.has(clean)) continue;
    let parsed: URL;
    try {
      parsed = new URL(clean);
    } catch {
      continue;
    }
    if (!['http:', 'https:'].includes(parsed.protocol)) continue;
    const host = parsed.hostname.toLowerCase();
    const path = parsed.pathname;

    if (isDomainOrSubdomain(host, 'loom.com') && path.includes('/share/')) {
      const id = path.split('/share/')[1]?.split(/[/?#]/)[0];
      if (id && SAFE_MEDIA_ID.test(id)) {
        seen.add(clean);
        items.push({ kind: 'loom', label: 'Loom Video Mail', url: clean, embedUrl: `https://www.loom.com/embed/${id}` });
      }
    } else if (isDomainOrSubdomain(host, 'youtube.com') || host === 'youtu.be') {
      const id = host === 'youtu.be' ? path.slice(1).split('/')[0] : parsed.searchParams.get('v');
      if (id && SAFE_MEDIA_ID.test(id)) {
        seen.add(clean);
        items.push({ kind: 'youtube', label: 'YouTube Video', url: clean, embedUrl: `https://www.youtube-nocookie.com/embed/${id}` });
      }
    } else if (isDomainOrSubdomain(host, 'vimeo.com')) {
      const id = path.split('/').filter(Boolean)[0];
      if (id && /^\d+$/.test(id)) {
        seen.add(clean);
        items.push({ kind: 'vimeo', label: 'Vimeo Video', url: clean, embedUrl: `https://player.vimeo.com/video/${id}` });
      }
    } else if (/\.(mp4|webm|mov|m4v)$/i.test(path)) {
      seen.add(clean);
      items.push({ kind: 'video', label: 'Video Attachment', url: clean });
    } else if (host === 'meet.google.com' || isDomainOrSubdomain(host, 'zoom.us')) {
      seen.add(clean);
      items.push({ kind: 'meeting', label: isDomainOrSubdomain(host, 'zoom.us') ? 'Zoom Meeting' : 'Google Meet', url: clean });
    }
  }
  return items;
}

export function allDayLastDate(end:Date){return end.getHours()===0&&end.getMinutes()===0&&end.getSeconds()===0?addDays(end,-1):end;}
