import {validateRequest as validateBase,RenderError,sha} from '../request.mjs';
export {sha};
// A distinct protocol permits transparent Canvas without weakening the old board contract.
export function validateRequest(v,profile){
 if(v?.board?.background!=='transparent'&&!/^#[0-9a-f]{6}$/i.test(v?.board?.background??''))throw new RenderError('ARTBOARD_INPUT_INVALID');
 return validateBase({...v,board:{...v.board,background:v.board.background==='transparent'?'#000000':v.board.background}},profile);
}
