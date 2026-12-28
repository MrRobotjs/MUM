import useSWR from 'swr';
import {useEffect,useRef,useState,useSyncExternalStore} from 'react';
import {useAuth} from '../contexts/AuthContext';
import {getAccessToken,getAuthSnapshot,subscribeToAuthStore} from '../store/authStore';
import {watchNotificationInbox} from '../lib/notificationRealtime';
import {fetchNotifications,changeNotifications,NOTIFICATIONS_EVENT,type NotificationOperation} from '../lib/notifications';
export type {Notification} from '../lib/notifications';
export const useNotifications=()=>{
 // Every account has an inbox scoped to its current sign-in and permissions.
 const{user,isAdministrator,hasPermission}=useAuth(),actor=user?.uuid;
 const {accessToken:token,generation}=useSyncExternalStore(subscribeToAuthStore,getAuthSnapshot,getAuthSnapshot);
 const key=actor?['/api/notifications',actor,generation,isAdministrator,hasPermission('view_issues'),hasPermission('review_issues'),hasPermission('reveal_anonymous_reporters'),hasPermission('review_requests')] as const:null;
 const state=useSWR(key,([,owner])=>fetchNotifications(owner),{keepPreviousData:false});
 const [pending,setPending]=useState(false),[actionError,setActionError]=useState<string|null>(null),active=useRef(true),current=useRef(actor);current.current=actor;
 useEffect(()=>{active.current=true;return()=>{active.current=false}},[]);
 useEffect(()=>{setActionError(null);setPending(false)},[actor]);
 useEffect(()=>{if(actor&&token)return watchNotificationInbox(actor,()=>{if(current.current===actor)void state.mutate().catch(()=>{});});},[actor,token,state.mutate]);
 useEffect(()=>{const changed=(e:Event)=>{if((e as CustomEvent<{actor_uuid:string}>).detail?.actor_uuid===actor)void state.mutate().catch(()=>{});};window.addEventListener(NOTIFICATIONS_EVENT,changed);return()=>window.removeEventListener(NOTIFICATIONS_EVENT,changed);},[actor,state.mutate]);
 const snapshot=state.data?.actor_uuid===actor&&!state.error?state.data:undefined;
 // Undo runs from an earlier render, so changes start from the newest inbox.
 const latest=useRef(snapshot);latest.current=snapshot;
 // The IDs that were changed, or null when nothing was.
 const run=async(operation:NotificationOperation,ids:number[]=[]):Promise<number[]|null>=>{
  const base=latest.current;if(!base||pending||actionError)return null;
  const owner=actor,token=getAccessToken();setPending(true);
  try{const done=await changeNotifications(base,operation,ids);if(active.current&&current.current===owner&&token===getAccessToken()){setActionError(null);await state.mutate();return done.notification_ids;}}
  catch{if(active.current&&current.current===owner&&token===getAccessToken())setActionError('Change could not be confirmed. Refresh and inspect before another attempt.');}
  finally{if(active.current&&current.current===owner)setPending(false);}
  return null;
 };
 return{notifications:snapshot?.notifications??[],unreadCount:snapshot?.unread_count??0,total:snapshot?.total??0,loading:state.isLoading,pending,error:state.error||actionError||(!actor?'Sign in to see notifications.':null),refresh:async()=>{setActionError(null);await state.mutate();},markAsRead:async(id:number)=>run('read',[id]),markAllAsRead:async()=>run('read_all'),dismiss:async(id:number)=>run('dismiss',[id]),dismissAll:async()=>run('dismiss_all'),restore:async(ids:number[])=>run('restore',ids)};
};
