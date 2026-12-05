import {getAccessToken} from '../../store/authStore'
import {changeAdminRoleMembership,membershipTargets,fetchAdminRoleCandidates,type CandidateSnapshot} from '../../lib/adminRoleMemberships'
import { useState, useEffect, useRef } from 'react'
import { AdminRole, useRoleMembers, useRoleCandidates } from '../../hooks/useRoles'
import type { AdminRoleMember } from '../../lib/adminRoleReads'
import { serviceLabel } from '../../hooks/useBadgeCatalog'
import { useAlerts } from '../../contexts'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { ResponsiveDialog } from '@/components/ui/responsive-dialog'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { FontAwesomeIcon } from '@fortawesome/react-fontawesome'
import { Spinner } from '@/components/ui/spinner'
import {
  faCircleInfo,
  faMagnifyingGlass,
  faUserMinus,
  faUserPlus,
  faUsers,
  faUsersSlash
} from '@fortawesome/free-solid-svg-icons'
import { InfoButton } from '../common/InfoButton';
interface RoleMembersTabProps {
  role: AdminRole
  onUpdate: () => Promise<void>
}

export const RoleMembersTab = ({ role, onUpdate }: RoleMembersTabProps) => {
  const { success, error: showError } = useAlerts()
  const [searchQuery, setSearchQuery] = useState('')
  const [addModalOpen, setAddModalOpen] = useState(false)
  const [selectedUsers, setSelectedUsers] = useState<string[]>([])
  const [submitting, setSubmitting] = useState(false)
  const isAutoManaged = role.is_auto_managed

  const {actor,snapshot: memberSnapshot,members, loading: membersLoading, error: membersError, refresh: refreshMembers} = useRoleMembers(role.id)
  const candidateRead=useRoleCandidates(role.id,addModalOpen && role.member_assignment_available)
  const [selectionSnapshot,setSelectionSnapshot]=useState<CandidateSnapshot|null>(null)
  const active=useRef(true),pending=useRef(false),currentActor=useRef(actor),currentRole=useRef(role)
  currentActor.current=actor;currentRole.current=role
  useEffect(()=>{active.current=true;return()=>{active.current=false}},[])
  useEffect(()=>{setAddModalOpen(false);setSelectionSnapshot(null);setSelectedUsers([])},[actor,role.id])
  useEffect(()=>{if(addModalOpen && !selectionSnapshot && candidateRead.snapshot)setSelectionSnapshot(candidateRead.snapshot)},[addModalOpen,selectionSnapshot,candidateRead.snapshot])
  const filteredMembers = members.filter(member => member.username.toLowerCase().includes(searchQuery.toLowerCase()))
  const availableUsers=(selectionSnapshot?.candidates??[]).map(user=>({...user,display_name:user.username}))
  const candidateStale=Boolean(selectionSnapshot && (selectionSnapshot.actor_uuid!==actor || selectionSnapshot.role_id!==role.id || selectionSnapshot.snapshot_revision!==role.snapshot_revision || candidateRead.snapshot && candidateRead.snapshot.snapshot_revision>selectionSnapshot.snapshot_revision))
  const candidateUnavailable=Boolean(candidateRead.error)||candidateStale||!selectionSnapshot
  const isOwner = (userType: string) => userType === 'owner'
  const administrator = role.permissions.some((permission) => permission.name === 'administrator')
  // Where a person is and what holding this role means for them now.
  const personNote = (person: AdminRoleMember) =>
    person.user_type === 'service' ? `${serviceLabel(person.service_type ?? '')} · ${person.server_nickname ?? ''} · moves to their MUM account when they get one`
      : administrator && !person.has_password ? 'Admin access starts when they set a password'
      : null
  const refreshCandidates=async()=>{
    if(pending.current || !role.member_assignment_available)return
    const owner=actor,token=getAccessToken();pending.current=true;setSubmitting(true);setSelectedUsers([])
    try{const [snapshot]=await Promise.all([candidateRead.refresh(),onUpdate()]);if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken())setSelectionSnapshot(snapshot??null)}
    catch{if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken())showError('Could not read complete current candidates. Try refreshing again.')}
    finally{pending.current=false;if(active.current)setSubmitting(false)}
  }
  const handleOpenAddModal = async () => {
    if (!actor || !role.member_assignment_available || pending.current) return
    const owner=actor,token=getAccessToken();pending.current=true;setSubmitting(true);setSelectedUsers([])
    try{const [snapshot]=await Promise.all([fetchAdminRoleCandidates(actor,role.id),onUpdate()]);if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken()&&currentRole.current.member_assignment_available){setSelectionSnapshot(snapshot);setAddModalOpen(true)}}
    catch{if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken())showError('Could not read complete current candidates. Try refreshing again.')}
    finally{pending.current=false;if(active.current)setSubmitting(false)}
  }
  const handleAddMembers = async () => {
    if(!actor||!role.member_assignment_available||pending.current||candidateUnavailable||!selectionSnapshot)return
    const owner=actor,token=getAccessToken();pending.current=true;setSubmitting(true)
    try{
      const targets=membershipTargets(selectionSnapshot.candidates,selectedUsers,'assign')
      await changeAdminRoleMembership(selectionSnapshot,'assign',targets)
      if(!active.current||currentActor.current!==owner||currentRole.current.id!==role.id||token!==getAccessToken())return
      success(`Added ${targets.length} member(s) to role '${role.name}'`)
      setAddModalOpen(false);setSelectedUsers([]);setSelectionSnapshot(null)
      await Promise.all([refreshMembers(),onUpdate()])
    }catch(error){if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken())showError((error as Error).message)}
    finally{pending.current=false;if(active.current)setSubmitting(false)}
  }
  const handleRemoveMember = async (memberUuid:string,username:string) => {
    if(!actor||!role.member_changes_available||pending.current||!memberSnapshot||membersError||memberSnapshot.snapshot_revision!==role.snapshot_revision)return
    if(!window.confirm(`Remove ${username} from this role? Their other role assignments will stay.`))return
    const owner=actor,token=getAccessToken();pending.current=true;setSubmitting(true)
    try{
      await changeAdminRoleMembership(memberSnapshot,'remove',membershipTargets(members,[memberUuid],'remove'))
      if(!active.current||currentActor.current!==owner||currentRole.current.id!==role.id||token!==getAccessToken())return
      success(`Removed ${username} from role '${role.name}'`)
      await Promise.all([refreshMembers(),onUpdate()])
    }catch(error){if(active.current&&currentActor.current===owner&&currentRole.current.id===role.id&&token===getAccessToken())showError((error as Error).message)}
    finally{pending.current=false;if(active.current)setSubmitting(false)}
  }
  const toggleUserSelection = (userUuid: string) => {
    if(submitting||candidateUnavailable)return
    setSelectedUsers(previous=>previous.includes(userUuid)?previous.filter(id=>id!==userUuid):previous.length<100?[...previous,userUuid]:previous)
  }

  return (
    <div className="space-y-6">
      {/* Members Overview Section */}
      <div className="space-y-4 rounded-lg border border-border bg-surface p-6">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faUsers} className="size-5 text-primary" />
            </div>
            <div>
              <div className="mb-1 flex flex-wrap items-center gap-2">
                <h2 className="text-xl font-semibold">Role Members</h2>
                {isAutoManaged && <span className="flex items-center gap-1"><Badge variant="outline">Auto-managed</Badge>
                  <InfoButton title="Auto-managed membership"><p>Assignments for this role are managed by the system, so members can’t be added or removed here.</p></InfoButton></span>}
              </div>
              <p className="text-sm text-muted-foreground">
                Give this role to anyone: MUM accounts, or server accounts that don't have one yet. You can only manage people ranked below you.
              </p>
              <p className="mt-1 text-sm">
                {membersError ? 'Membership unavailable' : membersLoading ? 'Loading membership…' : `${members.length} explicit assignment${members.length !== 1 ? 's' : ''} to this role`}
              </p>
            </div>
          </div>
          {!isAutoManaged && (
            <Button disabled={!role.member_assignment_available || submitting} onClick={handleOpenAddModal}>
              <FontAwesomeIcon icon={faUserPlus} className="mr-2 size-4" />
              Add Member
            </Button>
          )}
        </div>

      </div>

      {/* Members List Section */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/20">
              <FontAwesomeIcon icon={faUsers} className="size-5 text-primary" />
            </div>
            <div>
              <CardTitle className="mb-1 text-xl font-semibold">Member List</CardTitle>
              <CardDescription>Search the people who hold this role.</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="space-y-2">
            <Label className="text-sm font-medium">Search Members</Label>
            <div className="relative">
              <FontAwesomeIcon icon={faMagnifyingGlass} className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                type="text"
                placeholder="Search current members..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="h-11 pl-10"
              />
            </div>
          </div>

          {membersError ? <Alert variant="destructive"><AlertDescription>Could not read the complete membership. Refresh before reviewing.</AlertDescription><Button variant="outline" onClick={() => void refreshMembers()}>Refresh Members</Button></Alert> : membersLoading ? (
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
              <Spinner className="size-4 text-muted-foreground" />
              Loading members...
            </div>
          ) : filteredMembers.length === 0 ? (
            <div className="py-12 text-center">
              <FontAwesomeIcon icon={faUsersSlash} className="mb-4 text-4xl text-muted-foreground/30" />
              <h4 className="mb-2 text-lg font-semibold">No Members</h4>
              <p className="mb-4 text-sm text-muted-foreground">
                {searchQuery
                  ? 'No members match your search.'
                  : "This role doesn't have any members assigned yet."}
              </p>
              {!searchQuery && !isAutoManaged && (
                <Button disabled={!role.member_assignment_available || submitting} size="sm" onClick={handleOpenAddModal}>
                  <FontAwesomeIcon icon={faUserPlus} className="mr-2 size-4" />
                  Add First Member
                </Button>
              )}
            </div>
          ) : (
            <div className="space-y-3">
              {filteredMembers.map((member) => {
                const memberIsOwner = isOwner(member.user_type)

                return (
                  <div
                    key={member.uuid}
                    className="flex items-center justify-between rounded-lg border border-border bg-background p-4 transition-colors hover:bg-accent/50"
                  >
                    <div className="flex items-center gap-4">
                      <Avatar className="size-12">
                        <AvatarImage src="" alt={member.username} />
                        <AvatarFallback>
                          {(member.username || member.uuid).charAt(0).toUpperCase()}
                        </AvatarFallback>
                      </Avatar>
                      <div>
                        <div className="font-semibold">{member.username || member.uuid}</div>
                        {memberIsOwner && <Badge className="mt-1">Owner</Badge>}
                        {!memberIsOwner && <Badge variant="secondary" className="mt-1">{member.user_type === 'service' ? 'Server account' : 'Assigned'}</Badge>}
                        {personNote(member) && <p className="mt-1 text-xs text-muted-foreground">{personNote(member)}</p>}
                      </div>
                    </div>
                    {!isAutoManaged && (
                      <div className="flex items-center gap-2">
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-destructive hover:bg-destructive/10"
                          disabled={!role.member_changes_available || !member.can_remove || submitting || membersLoading || Boolean(membersError) || memberSnapshot?.snapshot_revision!==role.snapshot_revision}
                          onClick={() => handleRemoveMember(member.uuid, member.username || member.uuid)}
                        >
                          <FontAwesomeIcon icon={faUserMinus} className="mr-1 size-4" />
                          Remove
                        </Button>
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Add Member Modal */}
      <ResponsiveDialog size="md"
        open={addModalOpen}
        onOpenChange={open=>{if(!submitting)setAddModalOpen(open)}}
        title="Add People to Role"
        footer={[
          <Button
            key="cancel"
            variant="outline"
            onClick={() => setAddModalOpen(false)}
            disabled={submitting}
          >
            Cancel
          </Button>,
          <Button key="refresh" variant="outline" onClick={()=>void refreshCandidates()} disabled={submitting}>Refresh Candidates</Button>,
          <Button key="add" onClick={handleAddMembers} disabled={submitting || candidateUnavailable || !selectedUsers.length}>
            {submitting ? 'Adding...' : `Add ${selectedUsers.length} ${selectedUsers.length === 1 ? 'person' : 'people'}`}
          </Button>,
        ]}
      >
        <div className="space-y-4">
          {candidateRead.loading && !selectionSnapshot ? <div className="flex items-center gap-2 text-sm text-muted-foreground"><Spinner className="size-4 text-muted-foreground" />Loading eligible accounts…</div> : candidateRead.error || candidateStale || !role.member_assignment_available ? <Alert variant="destructive"><AlertDescription>Role or candidate accounts changed or could not be read completely. Refresh candidates before selecting users.</AlertDescription></Alert> : availableUsers.length === 0 ? (
            <Alert variant="info">
              <FontAwesomeIcon icon={faCircleInfo} />
              <AlertDescription>
                Everyone who can get this role already has it, or ranks too high for you to change.
              </AlertDescription>
            </Alert>
          ) : (
            <>
              <p className="text-sm text-muted-foreground">
                Select up to 100 people. Server accounts keep the role until they get a MUM account, then it moves to that account. Other roles don't change.
              </p>

              <div className="max-h-96 space-y-2 overflow-y-auto">
                {availableUsers.map((user) => {
                  const checkboxId = `user-${user.uuid}`
                  const isSelected = selectedUsers.includes(user.uuid)


                  return (
                    <div
                      key={user.uuid}
                      className="flex items-center gap-3 rounded-lg border border-border p-3 hover:bg-accent/50"
                    >
                      <Checkbox
                        id={checkboxId}
                        checked={isSelected}
                        disabled={submitting || candidateUnavailable}
                        onCheckedChange={() => toggleUserSelection(user.uuid)}
                      />
                      <Label htmlFor={checkboxId} className="flex flex-1 cursor-pointer items-center gap-3">
                        <Avatar className="size-10">
                          <AvatarImage src="" alt={user.display_name} />
                          <AvatarFallback>
                            {(user.display_name || '?').charAt(0).toUpperCase()}
                          </AvatarFallback>
                        </Avatar>
                        <div className="flex-1">
                          <div className="flex items-center gap-2">
                            <div className="font-medium">{user.display_name || 'Unnamed account'}</div>
                            <Badge variant="outline" className="text-xs">{user.user_type === 'service' ? 'Server account' : user.user_type === 'owner' ? 'Owner' : 'MUM account'}</Badge>
                          </div>
                          {personNote(user) && <p className="text-xs text-muted-foreground">{personNote(user)}</p>}

                        </div>
                      </Label>
                    </div>
                  )
                })}
              </div>
            </>
          )}
        </div>
      </ResponsiveDialog>
    </div>
  )
}
