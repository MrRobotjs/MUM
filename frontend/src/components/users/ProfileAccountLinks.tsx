import { appLinks } from '../../router/appLinks';
import {useEffect,useMemo,useRef,useState} from 'react';
import {useNavigate} from '@tanstack/react-router';
import {getAccessToken} from '../../store/authStore';
import type {UserDetail} from '../../lib/profileMetadata';
import {useProfileAccountSnapshot} from '../../hooks/useProfileAccountSnapshot';
import {ProfileLinkController} from '../../lib/profileLinkController';
import {prepareAccountLink,AccountLinkWriteError} from '../../lib/accountLinks';
import {useAuth} from '../../contexts/AuthContext';
import {fetchAccountLeftover,fetchProfileAccountLinks,type AccountLeftover} from '../../lib/serviceAccounts';
import {leftoverOffer,movingAccount,pickMoving,reverseMove,startMove,type MoveDraft,type MoveSide} from '../../lib/accountMove';
import {EditOperationsClient,editOutcomeMessage,runEditOperation} from '../../lib/editOperations';
import {ServiceAccountsCard} from './ServiceAccountsCard';
import {ServiceAccountLinkModal} from './ServiceAccountLinkModal';
import {AccountMovePreview} from './AccountMovePreview';
import {MoveDestinationDialog} from './MoveDestinationDialog';
import {Card,CardContent} from '../ui/card';
import {CardActions} from '../common/CardActions';
import {ConfirmAction,SettingHeader,SettingIcon} from './AccountSettings';
import {FontAwesomeIcon} from '@fortawesome/react-fontawesome';
import {faUser} from '@fortawesome/free-solid-svg-icons';
import {Button} from '../ui/button';
// MUM profiles have no picture yet (uploading one is a later feature): the initial stands in.
import {AvatarName} from './AccountAvatar';
import {Link} from '@tanstack/react-router';

// What the preview knows about a move from the server: whether it can happen
// and, if not, why.
type MoveCheck = {draft: MoveDraft; canMove: boolean; blocked: string | null};

export function ProfileAccountLinks({user,refreshUser}:{user:UserDetail;refreshUser:()=>Promise<unknown>}) {
  const {hasPermission}=useAuth();
  const service=user.user_type==='service';
  const target=service?user.linked_local_user?.uuid:user.uuid;
  const {actor,session,state,page,outOfReach}=useProfileAccountSnapshot(target);
  const navigate=useNavigate();
  const visible=useRef<unknown>(null);
  const context=useMemo(()=>{
    const value:{controller:ProfileLinkController;running:boolean}={controller:null as unknown as ProfileLinkController,running:false};
    value.controller=new ProfileLinkController(actor??'',target??'',()=>visible.current===value);
    return value;
  },[actor,target,user.uuid,session.accessToken]);
  visible.current=context;
  useEffect(()=>{visible.current=context;return ()=>{if(visible.current===context)visible.current=null;};},[context]);
  const [,redraw]=useState(0);
  const [notice,setNotice]=useState<{context:unknown;text:string}|null>(null);
  const [modal,setModal]=useState<unknown>(null);
  const [unlinking,setUnlinking]=useState<{context:unknown;uuid:string}|null>(null);
  const [moving,setMoving]=useState<{context:unknown;draft:MoveDraft}|null>(null);
  const [check,setCheck]=useState<MoveCheck|null>(null);
  const [picking,setPicking]=useState<{context:unknown;uuid:string}|null>(null);
  // The delete offer belongs to the page, not to the controller context: a
  // move can change whose account a server account's page shows.
  const [offer,setOffer]=useState<{page:string;uuid:string;leftover:AccountLeftover}|null>(null);
  // A move whose outcome is unknown blocks further changes until a reload.
  const [moveUncertain,setMoveUncertain]=useState<unknown>(null);
  const current=()=>context.controller.current();
  const blocked=context.running||!!context.controller.uncertain||moveUncertain===context;
  const message=notice&&(notice.context===context||notice.context===user.uuid)?notice.text:'';
  const draft=moving?.context===context?moving.draft:null;
  const owner=service?user.linked_local_user?.display_name||user.linked_local_user?.username||'the local account':user.display_name||user.username||'this profile';
  const here:MoveSide|null=page&&target?{uuid:target,name:owner,accounts:page.linked_accounts}:null;

  // The preview asks the server whether this exact move is possible.
  useEffect(()=>{
    if(!draft||!actor)return;
    let cancelled=false;
    setCheck(null);
    prepareAccountLink(actor,draft.to.uuid,draft.service).then(p=>{
      if(cancelled)return;
      if(p.owner_uuid!==draft.from.uuid){setCheck({draft,canMove:false,blocked:'This server account changed owner since the preview opened. Close it and try again.'});return;}
      setCheck({draft,canMove:p.can_move,blocked:p.can_move?null:`You can't move this server account to ${draft.to.name}.`});
    },()=>{if(!cancelled)setCheck({draft,canMove:false,blocked:'This move is unavailable. Refresh and try again.'});});
    return ()=>{cancelled=true;};
  },[draft,actor]);

  const side=async(uuid:string,name:string):Promise<MoveSide>=>{
    const links=await fetchProfileAccountLinks(actor??'',uuid);
    return {uuid,name,accounts:links.linked_accounts};
  };
  const preview=async(build:()=>Promise<MoveDraft>)=>{
    if(blocked||!current())return;
    try{const next=await build();if(current())setMoving({context,draft:next});}
    catch(error){if(current())setNotice({context,text:String(error instanceof Error?error.message:error)});}
  };

  const change=async(uuid:string,action:'link'|'unlink')=>{
    if(!page||context.running||context.controller.uncertain||!current())return;
    const account=(action==='link'?page.available_accounts:page.linked_accounts).find(a=>a.uuid===uuid);
    if(!account)return;
    setModal(null);
    // An account someone else owns moves here, after a preview.
    if(action==='link'&&account.owner){
      const from=account.owner;
      if(here)await preview(async()=>startMove(await side(from.uuid,from.name),here,uuid));
      return;
    }
    context.running=true;redraw(x=>x+1);
    try{
      // Choosing an account in the link dialog, or confirming an unlink, is the
      // confirmation; removing someone's only way to sign in is asked again.
      const result=await context.controller.change(uuid,action,prepared=>!prepared.last_sign_in||confirm('This is the only way this person signs in to MUM. After unlinking they will not be able to sign in until they get another way, such as a MUM password. Unlink anyway?'));
      if(!result||!current())return;
      setModal(null);setNotice({context,text:'Ownership change confirmed.'});
      try{await Promise.all([state.mutate(),refreshUser()]);}
      catch{if(current())setNotice({context,text:'Ownership change confirmed. Reload the profile to refresh its display.'});}
    }catch(error){if(current())setNotice({context,text:String(error instanceof Error?error.message:error)});}
    finally{context.running=false;setUnlinking(null);if(current())redraw(x=>x+1);}
  };

  const confirmMove=async()=>{
    if(!draft||!actor||context.running||!current())return;
    const account=movingAccount(draft);
    // The move is made by the account it goes to, like a link.
    const controller=new ProfileLinkController(actor,draft.to.uuid,()=>visible.current===context);
    context.running=true;redraw(x=>x+1);
    try{
      const result=await controller.move(draft.service,draft.from.uuid,prepared=>!prepared.move_last_sign_in||confirm(`This is the only way ${draft.from.name} signs in to MUM. After the move they will not be able to sign in until they get another way, such as a MUM password. Move anyway?`));
      if(!result||!current())return;
      setMoving(null);
      // The notice and offer belong to the page: refreshing it can change
      // whose account a server account's page shows.
      const page=user.uuid;
      setNotice({context:page,text:`${account.external_username||'The server account'} now belongs to ${draft.to.name}.`});
      try{
        const leftover=await fetchAccountLeftover(draft.from.uuid);
        if(hasPermission('delete_users')&&leftoverOffer(leftover))setOffer({page,uuid:draft.from.uuid,leftover});
      }catch{/* No offer when the account can't be read. */}
      try{await Promise.all([state.mutate(),refreshUser()]);}catch{/* The notice already says the move happened. */}
    }catch(error){
      if(!current())return;
      if(error instanceof AccountLinkWriteError&&error.uncertain){setMoveUncertain(context);setNotice({context,text:'The move outcome is unknown. Reload this page before making another change.'});}
      else setNotice({context,text:String(error instanceof Error?error.message:error)});
    }finally{context.running=false;if(current())redraw(x=>x+1);}
  };

  const deleteLeftover=async()=>{
    if(!offer||offer.page!==user.uuid||context.running||!current())return;
    context.running=true;redraw(x=>x+1);
    try{
      const receipt=await runEditOperation(new EditOperationsClient(),[offer.uuid],{action:'delete_users'});
      const problem=editOutcomeMessage([receipt]);
      if(!current())return;
      setOffer(null);
      if(problem){setNotice({context,text:`${offer.leftover.name} was not deleted: ${problem}`});return;}
      if(offer.uuid===target){void navigate({to:'/admin/settings/people'});return;}
      setNotice({context,text:`${offer.leftover.name} was deleted.`});
    }catch(error){if(current())setNotice({context,text:String(error instanceof Error?error.message:error)});}
    finally{context.running=false;if(current())redraw(x=>x+1);}
  };

  const reconcile=async()=>{
    if(context.running||!current())return;
    context.running=true;redraw(x=>x+1);
    try{
      const result=await context.controller.reconcile();
      if(!current())return;
      await state.mutate({page:result.accounts,token:getAccessToken()},false);
      if(!current())return;
      setNotice({context,text:result.linked?'Current ownership read: this service account is linked to the selected local account. Make a new explicit choice if needed.':'Current ownership read: this service account is not linked to the selected local account. Make a new explicit choice if needed.'});
      await refreshUser();
    }catch(error){if(current())setNotice({context,text:String(error instanceof Error?error.message:error)});}
    finally{context.running=false;if(current())redraw(x=>x+1);}
  };
  if(!target)return null;
  const linked=page?.linked_accounts.find(a=>a.uuid===user.uuid);
  const linkable=!!(page?.can_link&&!blocked);
  const asking=unlinking?.context===context?(page?.linked_accounts.find(a=>a.uuid===unlinking.uuid)??null):null;
  const pickingAccount=picking?.context===context?(page?.linked_accounts.find(a=>a.uuid===picking.uuid)??null):null;
  const offerText=offer?.page===user.uuid?leftoverOffer(offer.leftover):null;
  const reversed=draft?reverseMove(draft):null;
  const moveCheck=check?.draft===draft?check:null;
  const onMove=page&&!blocked&&!draft?(uuid:string)=>setPicking({context,uuid}):undefined;
  const status=<>
    {message&&<p className="text-sm text-muted-foreground" role="status">{message}</p>}
    {context.controller.uncertain&&<div><Button type="button" variant="outline" size="sm" disabled={context.running} onClick={()=>void reconcile()}>Read current ownership</Button></div>}
  </>;
  return <>
    {service?<><Card>
      <SettingHeader title="MUM profile" icon={<SettingIcon className="bg-primary/20 text-primary"><FontAwesomeIcon icon={faUser} /></SettingIcon>} summary={state.error?'Unavailable':!page?'Loading…':linked&&user.linked_local_user?<Link {...appLinks.user(user.linked_local_user.uuid)} className="account-profile-link"><AvatarName key={user.linked_local_user.uuid} url={null} name={user.linked_local_user.display_name||user.linked_local_user.username||'Local account'}/></Link>:linked?'Local account':'Not linked'}
        info={<><p>The MUM profile that owns this service account. Unlinking changes ownership in MUM only; access on the server doesn't change.</p>{linked&&user.linked_local_user?.email&&<p>Email: {user.linked_local_user.email}</p>}</>}
/>
      {(message||context.controller.uncertain||state.error)&&<CardContent className="space-y-3">{state.error&&<p className="text-sm text-destructive">{outOfReach?'You can only change the linked accounts of people whose highest role is below yours, and not your own.':'Current ownership is unavailable.'}</p>}{status}</CardContent>}
    </Card>
    {linked&&<ServiceAccountsCard accounts={page?.linked_accounts??[]} currentUuid={user.uuid} title="Linked service accounts" description="Every media server account owned by the same MUM profile, including this one. Linking, unlinking or moving changes which MUM profile owns the account; it doesn't change access on the server." onLink={linkable?()=>setModal(context):undefined} onMove={onMove} onUnlink={page?.can_unlink&&!blocked?uuid=>setUnlinking({context,uuid}):undefined}/>}
    </>:<ServiceAccountsCard accounts={page?.linked_accounts??[]} loading={!state.error&&!page} error={state.error} onLink={linkable?()=>setModal(context):undefined} onMove={onMove} onUnlink={page?.can_unlink&&!blocked?uuid=>setUnlinking({context,uuid}):undefined}>{(message||context.controller.uncertain)&&status}</ServiceAccountsCard>}
    {draft&&<AccountMovePreview draft={draft} busy={context.running||!moveCheck} blocked={moveCheck?.blocked}
      onPick={uuid=>setMoving({context,draft:pickMoving(draft,uuid)})}
      onReverse={reversed?()=>setMoving({context,draft:reversed}):undefined}
      onCancel={()=>setMoving(null)} onConfirm={()=>void confirmMove()}/>}
    {offerText&&offer&&<Card>
      <CardContent className="space-y-3">
        <p className="text-sm">{offerText}</p>
        <CardActions>
          <Button type="button" variant="outline" disabled={context.running} onClick={()=>setOffer(null)}>Keep it</Button>
          <Button type="button" variant="destructive" disabled={context.running} onClick={()=>void deleteLeftover()}>Delete {offer.leftover.name}</Button>
        </CardActions>
      </CardContent>
    </Card>}
    <ServiceAccountLinkModal key={`${actor}:${target}`} open={modal===context&&!blocked&&!!page?.can_link} onClose={()=>setModal(null)} accounts={page?.available_accounts??[]} loading={!page&&!state.error} error={state.error} ownerName={owner} onSubmit={uuid=>change(uuid,'link')}/>
    <MoveDestinationDialog open={!!pickingAccount} accountName={pickingAccount?.external_username||'this server account'} exclude={target}
      onClose={()=>setPicking(null)}
      onChoose={destination=>{const uuid=picking?.uuid;setPicking(null);if(uuid&&here)void preview(async()=>startMove(here,await side(destination.uuid,destination.displayName),uuid));}}/>
    <ConfirmAction open={asking!==null} onOpenChange={value=>{if(!value)setUnlinking(null);}} title={`Unlink ${asking?.external_username||'this service account'}?`} confirmLabel="Unlink" destructive busy={context.running} onConfirm={()=>{if(asking)void change(asking.uuid,'unlink');}}>
      It will no longer be owned by {owner}. This changes ownership in MUM only; access on the server doesn't change.
    </ConfirmAction>
  </>;
}
